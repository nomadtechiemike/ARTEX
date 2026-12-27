# ARTEX platform build plan

The consolidated program for evolving ARTEX into a best-in-class autonomous
offensive-security platform by harvesting the strongest ideas from Decepticon
(and others) onto ARTEX's existing spine. This is the index; each workstream
links to its own spec.

## North star

One self-hosted platform that keeps ARTEX's moat — **evidence-bound findings and
hard scope enforcement** — while gaining Decepticon's breadth (specialists,
kill-chain methodology, AD/C2 reach) and a native desktop experience.

## Principles (non-negotiable)

1. **ARTEX is the base.** We extend the working planner/worker/graph/traffic/
   runner/UI. We do not rebuild it and we do not run a second orchestrator.
2. **One authority.** One planner (sole intent generator), one evidence model,
   one persistence model, one approval authority.
3. **Preserve the moat.** Every new capability must keep findings bound to the
   evidence that proves them and must respect scope/deny gates.
4. **Config over rewrite.** Prefer new DB rows, prompts, and adapters over new
   subsystems wherever the data model already supports it.
5. **Clean-room from Decepticon.** ARTEX is AGPLv3; Decepticon is Apache-2.0.
   Reimplement ideas against observed behavior; copy a file only with provenance,
   notices, and a license review. See
   [decepticon source study](../../Decepticon) (sibling clone, not vendored).
6. **Every increment is mergeable and default-neutral.** New behavior ships behind
   a flag or an absent-config fallback, so `main` is always shippable.

## Workstreams

| # | Workstream | Spec | Unblocks |
|---|---|---|---|
| 1 | **Specialist worker profiles** (who does the work) | [specialist-worker-profiles.md](specialist-worker-profiles.md) | 2, 4 |
| 2 | **Planner playbooks + workflow templates** (kill-chain sequencing) | _to spec_ | — |
| 3 | **Interactive shell productionization** (governance gap, evidence, UI) | [interactive-shell.md](interactive-shell.md) | 4 |
| 4 | **Arsenal expansion** (AD/C2/interactsh + on-demand specialist containers) | _to spec_ | — |
| 5 | **Independent verifier stage** (a finding isn't proven by its own finder) | _to spec_ | — |
| 6 | **Tauri desktop** (thin client over the existing panel) | [desktop-tauri.md](desktop-tauri.md) | — |
| 7 | **Validation lab** (Juice Shop ✓, DVWA, Metasploitable, isolated target VM) | _to spec_ | all |

## Dependency logic

- **1 is the foundation.** Profiles are how breadth (4) and methodology (2)
  attach to the worker. Its Phase 1 is behavior-neutral plumbing — the safest
  possible first increment.
- **3 before 4's interactive tools.** AD/C2 are interactive; the shell must be
  productionized (at least the approval gate + evidence capture) before those
  tools are turned on by default.
- **7 runs alongside everything.** The lab is how we prove each increment works;
  Juice Shop already exists, so it validates from day one.
- **5 and 6 are independent tracks** that can proceed in parallel when there is
  capacity.

## Milestones

- **M1 — Profiles plumbing (workstream 1, Phase 1).** `worker.go` resolves a
  profile key with a base-`worker` fallback. No behavior change when no profiles
  are defined. *This is where we start.*
- **M2 — First profile + routing (1 Phase 2).** Planner profile hint + a
  `web_recon` profile using tools already in the image. Validated against Juice
  Shop.
- **M3 — Methodology layer (2).** Planner playbooks; optional workflow templates
  the planner instantiates but may deviate from.
- **M4 — Shell hardening (3).** Approval gate on `shell_open` + evidence
  transcript capture; docs already written.
- **M5 — Arsenal + AD profile (4, 1 Phase 3).** Package impacket/responder/
  smbclient (image or on-demand container); first internal-network profile.
- **M6 — Independent verifier (5).**
- **M7 — Desktop B1 (6).** Tauri shell over the existing panel; OS keychain for
  provider keys.
- **M8 — Lab expansion (7).** DVWA + a snapshotted Metasploitable target on an
  isolated host-only network.

Milestones are sequenced by dependency, not by calendar. Each lands on its own
branch, reviewed, before the next starts.

## Status

- [x] Decepticon studied; positioning and borrow-list agreed.
- [x] Interactive shell found to already exist; documented.
- [x] Specialist worker profiles specced.
- [x] **M1 done** (branch `feat/worker-profiles`): worker resolves a profile key
  from the intent payload, threaded through tools/prompt/wrap-up, with a
  validator seam (`SetWorkerProfileValidator`) that is unwired by default so
  behavior is unchanged. Unit tests + full `agent` suite green.
- [x] **M2 done** (branch `feat/worker-profiles`), in two default-neutral steps:
  - **M2a — plumbing.** The server wires the validator (`wireTools` →
    `SetWorkerProfileValidator`: a key is selectable only when it names an
    *enabled* `role='worker'` agent). The planner's `add_intent` gained an
    optional `profile` field, validated by the shared `acceptWorkerProfile`;
    an unknown/malformed value is dropped with a `profile_shadow_warning`
    rather than failing the intent. With no specialist agents in the DB every
    intent still resolves to the base worker.
  - **M2b — `web_recon` profile.** Seeded once by `seedWorkerProfiles`
    (server) as a **disabled**, `role='worker'` agent with a recon-focused
    prompt (base worker body + specialization, so all worker invariants hold)
    and bound to exactly the base worker's current tool set (via
    `ToolKeysForAgent("worker")`, so domain/traffic/shell declarations are all
    mirrored — `ToolResolve` filters by agent key and would otherwise strip
    them). It stays inert until an operator enables the row. Unit-tested;
    end-to-end routing against Juice Shop to be validated on a dev stack.
- [ ] **M2 live validation:** on a dev stack, enable `web_recon`, confirm the
  planner can route a recon intent to it and the worker resolves the profile
  (prompt + mirrored tools + 1800s budget).
- [x] **M7 / B1 scaffolded** (branch `feat/worker-profiles`): a Tauri v2 thin
  client in [`desktop/`](../desktop/) — a build-free static launcher (enter a
  local/remote ARTEX URL, TCP reachability test, connect) plus a dependency-light
  Rust backend (`detect_docker`, `probe_server`, config load/save). Spec in
  [desktop-tauri.md](desktop-tauri.md). **Compiles and links clean on the dev box**
  (webkit2gtk-4.1 installed; `cargo check` + `cargo build --release` both green,
  Tauri 2.13.1) — build the target dir on a native fs, see desktop README for the
  NTFS caveat. B2 (OS keychain + isolated panel window + auto-login) and B3
  (stack lifecycle + signed auto-update) are the next desktop phases.
