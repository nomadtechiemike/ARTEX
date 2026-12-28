# This fork — overview & index

Start here. This fork of [ARTEX](https://github.com/BaaRai/ARTEX) (AGPLv3) keeps
everything upstream does and adds a set of features we rely on. This folder is
the entry point for installing, configuring and running **our** version; the
deep per-feature docs live under `docs/` and are linked below.

> Upstream ARTEX is a self-hosted, multi-agent autonomous penetration-testing
> platform: a planner splits a goal into intents, workers run real tools in
> disposable sandboxes, and every finding stays bound to the assets and HTTP
> traffic that prove it. If you are new to the platform itself, read the
> top-level [`README.md`](../../README.md) and [`INSTALL.md`](../../INSTALL.md)
> first — this folder covers only what is specific to our fork.

## What this fork adds over upstream

| Feature | What it is | Deep doc |
| --- | --- | --- |
| **Claude subscription bridge (`claude-oauth`)** | Run the planner/workers/chat on a personal Claude subscription token via a Node sidecar (`sidecar/claude-bridge`) driving the Claude Agent SDK, instead of a pay-per-token API key. Includes a usage panel and the Models-API model picker. | [`docs/claude-oauth.md`](../claude-oauth.md), [`sidecar/claude-bridge/PROTOCOL.md`](../../sidecar/claude-bridge/PROTOCOL.md) |
| **Specialist worker profiles** | Multiple `role='worker'` agent identities with their own tool surface, prompt and model, selected per intent — on the existing planner/worker spine. | [`docs/specialist-worker-profiles.md`](../specialist-worker-profiles.md) |
| **Independent verifier (WS5)** | A verifier worker that independently reproduces a goal-closing finding (true → `reproduced`, fabricated → `false_positive`), with an independence invariant so a finding is never proven by its own finder. | [`docs/independent-verifier.md`](../independent-verifier.md), live proof: [`fork/ws5-verifier-proof.md`](ws5-verifier-proof.md) |
| **Desktop app (KORTEX)** | A Tauri v2 thin client surface for the panel, with a live-command monitor. | [`docs/desktop-tauri.md`](../desktop-tauri.md) |
| **Isolated dev stack** | A one-command local dev/test stack (`make dev-*`) on loopback ports `18787/18788`, isolated from any other instance on the host. | [`install.md`](install.md) |

## Why we build from source (not upstream's images)

Upstream's prebuilt `ghcr.io/baarai/artex` images **do not** include the
`claude-bridge` sidecar or this fork's database migrations. If you want the
subscription bridge (and the fork migration track), build from this checkout —
the dev stack and `INSTALL.md`'s "Build from this repository" path both do.

## Staying current with upstream

Upstream moves fast (hundreds of commits a month, mostly fixes/hardening in the
interception, sandbox and server layers). Our divergence lives almost entirely
in net-new files (`agent/claude_bridge_*`, `agent/worker_profile*`,
`sidecar/`, `desktop/`, `db/migrations_fork/`) plus small hooks into core files.
Sync by **merge** (not rebase — the branch is shared and has merge history), and
keep hooks minimal + push generic fixes upstream to shrink the divergence over
time. See [`configuration.md`](configuration.md#fork-migration-track) for how the
fork migration track coexists with upstream's migration engine.

## This folder

- [`install.md`](install.md) — install paths: the `make dev-*` dev stack, the
  production Compose build, and the `claude-bridge` sidecar.
- [`configuration.md`](configuration.md) — the environment variables and runtime
  settings specific to this fork, with pointers to the deep docs.
