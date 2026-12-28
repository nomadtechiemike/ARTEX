# Interactive sandbox shell (tmux-backed PTY sessions)

> **Status: experimental, off by default.** Enable only in deployments that understand the
> governance tradeoff in [Security model](#security-model). The feature is gated behind
> `ARTEX_SANDBOX_INTERACTIVE_SHELL` and additionally requires sandbox mode to be active.

ARTEX agents normally run tools as one-shot commands through the `Bash` tool, where every
invocation passes the argv-prefix interception and scope/deny gates. Some workflows need a
**persistent interactive process** instead — an SSH session, a Python REPL, an interactive
`nc`, `msfconsole`, `evil-winrm`, or any installed CLI that holds state across commands. The
interactive shell provides this without giving up the per-task network sandbox.

## Design

State lives in **tmux inside the task's worker container**, not in a long-lived ARTEX
connection:

- Each task gets a tmux server addressed by a per-task socket
  ([`sandboxShellSocket`](../agent/sandbox_shell.go)).
- ARTEX drives that server with ordinary **stateless `sandbox.Exec` calls**
  (`tmux -S <sock> new-session | send-keys | capture-pane | kill-session`).
- Because tmux holds the session, a PTY **survives across agent turns** with no new transport
  and no streaming connection to maintain.

Commands are passed to tmux **hex-encoded** (`send-keys -H`) so tmux's `;` command separator
can never split or mangle a payload. Interactive output is read back with `capture-pane`,
with quiet-period/settle detection and exit-code detection so the agent knows when a command
has finished versus when it is still producing output.

Implementation: [`agent/sandbox_shell.go`](../agent/sandbox_shell.go). Tool registration:
[`server/assembly.go`](../server/assembly.go) (added for every non-planner agent when the
feature is enabled and the worker is in sandbox mode).

## Tools

| Tool | Purpose | Read-only |
| --- | --- | --- |
| `shell_open` | Open a persistent PTY in the task's worker container. Returns `session_id`. Modes: `interactive` (wait for the initial prompt/silence) or `hands-free` (default — return immediately, poll with `shell_read`). | no |
| `shell_send` | Send keystrokes or a command to a session. Supports named keys (e.g. `ctrl+c`) and hex-encoded bytes. | no |
| `shell_read` | Read pane output, with quiet-period settle and exit-code detection. | yes |
| `shell_close` | Kill the tmux session and its processes. | no |
| `shell_list` | List active sessions for the current task. | yes |

Guidance baked into the tool descriptions: use `Bash` for one-shot commands; use the shell
tools only for genuinely interactive processes; always `shell_close` when done.

### Limits

Defaults and caps are defined at the top of
[`agent/sandbox_shell.go`](../agent/sandbox_shell.go):

- **8** concurrent sessions per task (`shell_open` refuses beyond this — close one first).
- Bounded rows/cols (24×80 default), read sizes (8 KiB default / 64 KiB max), line counts
  (200 default / 500 max), quiet windows, and per-call timeouts (15 s default / 30 s max).
- Session IDs are validated (`^s[0-9]{1,8}$`); task IDs are validated before use.

## Enabling

Set the environment variable on the component that assembles agent tools, and ensure the
worker runs in sandbox mode:

```bash
ARTEX_SANDBOX_INTERACTIVE_SHELL=1   # 1 / true / on / yes (case-insensitive)
```

With the variable unset or falsy, none of the `shell_*` tools are offered to any agent and the
interception surface is Bash-only.

## Security model

Read this before enabling in anything but a disposable lab.

**What still holds.** The interactive shell runs inside the same per-task worker container and
network as the Bash tool, so **network scope is unaffected**: egress is enforced at the
container / egress-proxy layer from the task's `ScopeDomains`, `ScopeCIDRs` and `DenyRules`.
An interactive process cannot reach an out-of-scope host just because it was launched from a
PTY. The 8-session cap, ID validation and timeouts bound resource use.

**The tradeoff.** ARTEX's argv-prefix interception inspects the argv of each `Exec`. For the
shell tools that argv is `tmux send-keys …` — so the command the model types *into* the pane
is **not** seen by the argv-prefix rules or the approval gates that govern the Bash tool. In
other words, argv-level allow/deny and the argv audit trail do **not** currently cover
interactively typed commands. This is the reason the feature is off by default.

**Operating guidance until the gaps below are closed:**

- Enable only where the network sandbox alone is an acceptable boundary (e.g. an isolated lab
  against targets you own), **not** where you rely on argv-prefix rules as a safety control.
- Treat an enabled deployment as "the agent may run any command the installed tools allow,
  within the task's network scope."

## Known gaps / roadmap

Tracked so the tradeoff is explicit and the path to default-on is written down.

1. **Argv governance (blocker for default-on).** Buffer keystrokes per session until `Enter`,
   reconstruct the command line, and run it through the existing interception pipeline before
   forwarding `send-keys`; fail closed on a denied command. Add a human-in-the-loop approval
   gate on `shell_open` itself.
2. **Evidence binding.** Persist pane transcripts as evidence artifacts keyed to the
   task/session, so a finding born in an interactive shell carries its transcript the way an
   HTTP finding carries its request/response.
3. **Operator visibility.** A read-only "Sessions" panel view backed by `shell_list` +
   `shell_read`, so a human can watch and interrupt a session.
4. **Lifecycle.** Teardown relies on the per-task worker container being destroyed (which kills
   the tmux server — no leak). Add an explicit teardown plus an idle-session reaper so a long
   task does not sit at the session cap.

This abstraction is also the intended home for future interactive/post-exploitation tooling
(AD chains via impacket/responder, OOB validation via interactsh, C2 clients): build those on
top of these session tools rather than reinventing a PTY layer.
