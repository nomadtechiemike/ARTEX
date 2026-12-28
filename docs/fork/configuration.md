# Configuration — this fork

A consolidated reference for the configuration that matters for **our** setup,
with pointers to the deep docs. Not every upstream variable is listed — see
[`.env.example`](../../.env.example) for the full set and
[`docs/OPS.md`](../OPS.md) for operations.

Secrets live in gitignored files (`.env`, `.env.dev`, `keys-dev/`) — never commit
them, and never commit a subscription token or a WireGuard key.

## LLM credentials

| Provider | How it's configured | Notes |
| --- | --- | --- |
| **Claude subscription (`claude-oauth`)** | **UI only** — LLM → Model profiles → Create → *Claude OAuth*; paste the `claude setup-token` token (`sk-ant-oat01-…`). | There is **no** env var and **no** server-wide setting. `CLAUDE_CODE_OAUTH_TOKEN` in the environment is ignored and scrubbed at startup. Model defaults to `opus`, effort `high`. Full detail + isolation guarantees: [`docs/claude-oauth.md`](../claude-oauth.md). |
| **Anthropic / OpenAI-compatible API key** | UI (LLM profiles) or `ANTHROPIC_API_KEY` / `OPENAI_API_KEY` in `.env`. | The non-subscription path; also the fallback when a subscription refuses an offensive turn. |
| **DeepSeek** | API key in `.env` / `.env.dev` (`DEEPSEEK_API_KEY`) or a UI profile; also selectable as the web-search source. | Note: DeepSeek's OpenAI-protocol endpoint does not support server-side search; the official web-search source needs the anthropic-protocol config. |
| **Local models (Ollama etc.)** | A UI profile pointing at the endpoint, **plus** the host in `ARTEX_LLM_PRIVATE_ENDPOINTS`. | See [Private LLM endpoints](#private-llm-endpoints) below and [`docs/local-models.md`](../local-models.md). |

### Subscription failover behaviour (fork)

A `claude-oauth` profile is the **end of any chain**: its work never fails over
to a profile billed per token (errors are "pinned", `llmpool.Pinned` /
`stayOnProfile`). Failing over *to* a subscription from a paid head is allowed.
When a subscription hits a limit, the task **parks** until the window resets
rather than being recorded as a failure; the usage panel shows the state.

## Private LLM endpoints

`ARTEX_LLM_PRIVATE_ENDPOINTS` is an opt-in allow-list of exact `host:port`
entries (comma-separated) that the LLM/model-list fetch may reach on a **private**
address — needed because the SSRF guard otherwise blocks private IPs. Use it for a
local Ollama or a LAN model host, e.g. `host.docker.internal:11434`.

- In the dev stack the value lives in `.env.dev` (gitignored) and is passed
  through to the `artex` service by `docker-compose.dev.yml`.
- A containerised worker reaching a host service may also need a host firewall
  rule scoped to the Docker bridge (e.g. `ufw allow from 172.18.0.0/16 to any
  port 11434`).

## Sandbox & runner

| Variable | Purpose |
| --- | --- |
| `ARTEX_RUNNER_TOKEN` | **Required** shared secret between the panel and `artex-runner` (`openssl rand -hex 32`). Compose refuses to start without it. |
| `ARTEX_SANDBOX` | `required` (default) — agent execution runs in disposable per-task worker containers. |
| `ARTEX_SANDBOX_INTERACTIVE_SHELL` | Opt-in tmux-backed interactive PTY sessions inside workers (off by default). |
| `ARTEX_EGRESS_NET` / `ARTEX_EGRESS_PROXY_IMAGE` | Worker-egress network + proxy image. Worker target traffic egresses **directly** on this branch (the experimental VPN egress overlay was removed). |

## Worker profiles (fork)

Specialist workers are **configuration, not code**: add an `agents` row with a
unique `key` and `role='worker'` (its own prompt, model/LLM profile, tool
bindings, budgets), then reference that key as an intent's `profile`. A profile
key is accepted only when it names an **enabled** `role='worker'` agent
(`SetWorkerProfileValidator`); an unknown value is dropped with a shadow warning
and the intent runs under the base worker. On a default deployment (no specialist
agents) every intent runs as the base worker. Design + phasing:
[`docs/specialist-worker-profiles.md`](../specialist-worker-profiles.md).

The **independent verifier** (WS5) is a worker profile used to reproduce a
goal-closing finding; it carries an `origin_finding` and refuses to verify a
finding it produced itself. See [`docs/independent-verifier.md`](../independent-verifier.md).

## Global runtime switches (UI)

System → Settings holds global toggles read live by new tasks: traffic capture,
global proxy, operation-constraint injection, web search (source + keys),
SSRF-verification URL, worker concurrency, and experimental features. These are
stored in the settings table, not env vars.

## Fork migration track

This fork keeps its own schema changes in `db/migrations_fork/`, applied to a
separate `fork_schema_migrations` table alongside upstream's `schema_migrations`.
`db.Open` runs **both** tracks (`openWithTracks` / `migrationTrack` in
`db/db.go` + `db/migrate.go`), threaded through upstream's named-migration engine.
This keeps fork schema out of upstream's migration numbering so the two don't
collide on a sync. The CI index-DB helper (`.github/scripts/setup-index-db.go`)
uses `db.Open`, so it applies both tracks too.

## Dev stack specifics

See [`install.md`](install.md#local-dev-stack). In short: project `artex-dev`,
env file `.env.dev`, ports `18787`/`18788` (loopback), data/keys under
`~/.artex-dev/`, driven by `make dev-*`.
