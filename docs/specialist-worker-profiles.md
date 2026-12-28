# Specialist worker profiles (design proposal)

> **Status: partly implemented.** The core spine is in: per-intent `profile`
> selection validated against enabled `role='worker'` agents
> (`agent/worker_profile.go`, `SetWorkerProfileValidator`, `acceptWorkerProfile`),
> profile-driven tool surface / prompt / wrap-up (M1/M2), and the independent
> verifier built on it (WS5, see [independent-verifier.md](independent-verifier.md)).
> Later phases (auto-dispatch, more seeded profiles) remain proposals. This doc
> is the design + phasing reference; the quick config recipe is in
> [fork/configuration.md](fork/configuration.md#worker-profiles-fork).

## Motivation

ARTEX runs a single generalist **worker** identity. That is fine for web/app
testing, where one worker with a broad toolbox can cover most intents. It scales
poorly to *breadth*: an Active Directory intent, a reversing intent, and a
web-injection intent want different tool surfaces, different system prompts, and
different model/budget choices. Giving one worker every tool also enlarges its
argv surface and makes least-privilege reasoning harder.

Decepticon solves this with **16 fixed persona agents** and a LangGraph
orchestrator that hands off between them. We can get the same specialization
benefits — focus, least-privilege tool surfaces, clearer audit — as
**configuration on the planner/worker spine we already have**, without adopting a
second orchestration runtime.

## What already exists (build on this, don't rebuild)

The data model already supports multiple agent identities with independent
configuration:

- **`agents` table** ([db/schema.sql](../db/schema.sql), `CREATE TABLE agents`):
  each row has a unique `key`, a `role` constrained to
  `('goals','main','planner','worker','assistant')`, and **per-agent**
  `current_prompt_id` (system prompt), `llm_profile_id` (model),
  `max_turns`, `run_seconds`, `web_search`, `interactive_shell`, and wrap-up
  prompts. Nothing stops several rows from sharing `role='worker'` with different
  keys and different everything-else.
- **`tools` table** ([db/schema.sql](../db/schema.sql), `CREATE TABLE tools`):
  each tool has `kind` (`builtin`, `shell`, …) and an `agents` JSONB array of
  agent keys. Tool→agent binding is just "is this agent key in `tools.agents`?"
  `kind='shell'` rows are **installed-CLI declarations** injected into that
  agent's Bash description (see [server/assembly.go](../server/assembly.go),
  `SetToolResolve`). This is already a per-agent least-privilege tool surface.

So "a worker that only sees the AD tools" is expressible **today** at the data
level. The gap is purely in execution.

### The one thing that is hardcoded

The worker always runs under the literal agent key `"worker"`. In
[agent/worker.go](../agent/worker.go) three call sites pass it:

- `renderSystem("worker", …)` — the system prompt (line ~485)
- `AugmentTools(…, "worker", base)` — tool assembly (line ~725)
- `wrapupSettlement("worker", …)` — wrap-up behavior (lines ~811–813)

Because of this, every worker is the same identity regardless of the intent.
**Generalizing this single binding is the core of the feature.**

## Design

A **worker profile** is just an `agents` row with `role='worker'` and a distinct
`key` (which must match the `agents.key` constraint `^[a-z][a-z0-9_]*$` — so
`web_recon`, `ad`, `web_exploit`; no hyphens), carrying its own:

- system prompt (`current_prompt_id`) — the specialist persona,
- tool bindings (its key listed in `tools.agents`), including `kind='shell'`
  installed-CLI hints and the `interactive_shell` flag,
- `llm_profile_id` — e.g. a cheaper model for recon, a stronger one for exploit,
- `run_seconds` / `max_turns` — a tighter or looser budget per specialty.

No new agent machinery is introduced. A profile reuses the whole existing
per-agent configuration surface. The base `worker` row stays as the default.

### Routing: how an intent selects a profile

Intents are `exploration_nodes` with `kind='intent'`
([db/schema.sql](../db/schema.sql)). They do not currently carry a profile.
Add an **optional profile hint** to the intent and resolve it at claim time:

1. **Planner-set hint (recommended).** The planner already decomposes goals into
   intents and knows the direction; let it tag each intent with a profile key
   (optional). Empty/absent → base `worker`.
2. **Rule mapping (fallback/augment).** An operator-editable mapping from
   signals to profiles (e.g. anchor `service=smb/ldap` → `ad`,
   `endpoint + form` → `web_exploit`). Useful when the planner omits a hint.
3. **Hard fallback.** An unknown or disabled profile key **never fails the
   intent** — it resolves to base `worker`. Fail *open to the generalist*, not
   closed to nothing.

Resolution order: explicit planner hint → rule mapping → base `worker`.

## Changes required (precise)

1. **Schema.** Add an optional `profile TEXT` to the intent node (column or a
   payload key), validated against enabled `role='worker'` agent keys;
   invalid → base `worker`.
2. **Planner.** Emit an optional profile with each intent (prompt guidance + a
   field the planner can set). Keep it optional so existing behavior is
   unchanged when no profiles are defined.
3. **worker.go.** Resolve `profileKey := intent.Profile || "worker"` once, and
   use it in all three hardcoded sites (`renderSystem`, `AugmentTools`,
   `wrapupSettlement`).
4. **Engine.** Carry the resolved profile from the claim path into the worker
   run context ([server/engine.go](../server/engine.go)).
5. **Seed profiles (migration).** Keep `worker` as the untouched default; add
   `web_recon` and `ad` rows (the latter defined but its tools pending
   packaging — see below).
6. **UI.** The agents page already edits agent rows; add profile authoring and
   the intent→profile mapping editor.

## Safety interaction

- **Least privilege improves.** Each profile sees only its bound tools, so the
  argv-interception surface per run is smaller and easier to reason about.
- **`interactive_shell` stays per-agent.** A post-exploitation profile can opt
  into the [interactive shell](interactive-shell.md) without enabling it for
  every worker — and its governance gaps apply only where it is turned on.
- **Scope/deny unchanged.** Network scope stays per-task and deny rules stay
  global; profiles change *which tools* an agent has, not *where it may reach*.

## First two profiles

- **A. `web_recon` — proves the routing with zero packaging.** The worker image
  ships `nmap`, `ffuf`, and `bbot` today (confirmed in
  [Dockerfile.worker](../Dockerfile.worker); it does **not** yet ship `sqlmap`,
  `nikto`, or `nuclei`). A recon/discovery profile bound to only these tools
  proves intent→profile routing end-to-end without touching any image.
- **B. `ad` — drives the breadth/packaging work.** Bind `impacket`, `responder`,
  `smbclient` (none are in the worker image today) and surface them either by
  adding to the worker image or via an **on-demand specialist container**
  (Decepticon's `ops_start` pattern). This profile is also the natural first
  consumer of the interactive shell for the Responder → ntlmrelayx →
  secretsdump chain.

A full `web_exploit` profile (sqlmap/nikto/nuclei/dalfox) sits between the two:
config plus a modest packaging add.

## Rollout phases

- **Phase 1 — plumbing, no behavior change.** `worker.go` profile resolution +
  base-`worker` fallback. With no profiles defined, every intent still runs the
  base worker exactly as today.
- **Phase 2 — first profile, config-only.** Planner profile hint + the
  `web_recon` profile using tools already in the image. Validates routing and
  the UI.
- **Phase 3 — breadth.** The `ad` profile + tool packaging (image or on-demand
  container) + opt-in interactive shell for post-exploitation.

## Open questions

- Does the **planner** choose the profile, or a separate cheap classifier step?
  Planner-set is simplest and reuses existing decomposition; a classifier is
  more decoupled but adds a hop.
- **Per-profile budgets** vs the task-level budget — do profiles get their own
  token/time ceilings, or inherit the task's?
- **Concurrency** — the engine already runs concurrent workers; confirm that
  mixed-profile workers on one task share the graph and scope cleanly (they
  should, since profiles change tools, not data access).
