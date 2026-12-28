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
| 5 | **Independent verifier stage** (a finding isn't proven by its own finder) | [independent-verifier.md](independent-verifier.md) | — |
| 6 | **Tauri desktop** (thin client over the existing panel) | [desktop-tauri.md](desktop-tauri.md) | — |
| 7 | **Validation lab** (Juice Shop ✓, DVWA, Metasploitable, isolated target VM) | _to spec_ | all |
| 8 | **Egress privacy gateway** (scrub IPs/secrets before any external LLM sees them) | _to spec_ | — |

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
- **8 is independent and small.** The privacy gateway is a self-contained scrub
  stage on the LLM egress path; it touches no planner/worker logic and can land
  whenever. It matters most once remote/hosted models are in play.

## Harvested borrows (competitive sweep, Dec 2026)

A survey of rival autonomous-pentest projects. Each item below is a *clean-room*
idea to reimplement against ARTEX abstractions — never a code copy — with the
source's license recorded for the provenance review if we ever do lift a file.
Only verified projects are listed; the pattern matters, not the vendor.

| Source | License | What we take | Fits | Why it strengthens the moat |
|---|---|---|---|---|
| **CyberStrike** (`CyberStrikeus/CyberStrike`, 4.6k★) | AGPL-3.0-only | **3-gate finding confirmation: baseline → attack → response-diff** (+ "canary" auto-verify) | WS5 | A concrete algorithm for the verifier stage: capture baseline response, send attack, diff. Directly answers the "Premature No's" critique — a finding is confirmed by *reproduction*, not by one agent's say-so. Same copyleft family, so a file-level lift is legally possible (stays AGPL). |
| **Xalgorix** (`xalgorix/xalgorix`, 1.8k★) | Apache-2.0 | **Separate verifier agent** ("exploit-verifies every finding; inconclusive ones flagged for review, never presented as confirmed") | WS5 | The architectural half of WS5: the finder never confirms its own finding. Apache-2.0 ⇒ clean-room-friendly like Decepticon. |
| **Xalgorix** | Apache-2.0 | **Dual-account IDOR/BOLA profile** — replay each request as account A, account B, and signed-out, then diff the answers (`XALGORIX_TARGET_AUTH_B`) | WS1 | A concrete, high-value specialist worker profile with a clear evidence story (the diff *is* the proof). |
| **Dark-Moon** (`ASCIT31/Dark-Moon`) | GPL-3.0 | **Egress privacy gateway** — tokenize sensitive values to deterministic placeholders (`IP_PRIVATE_001`, `HOST_INTERNAL_001`) before a prompt reaches the model | WS8 | Keeps real IPs/secrets off the wire to external LLMs — a genuine differentiator, aligned with treating target/operator data as private. GPLv3 is AGPLv3-compatible. |
| **Dark-Moon** | GPL-3.0 | **AD + Kubernetes specialist agents** (NetExec/BloodHound/Impacket; kubectl/Kubescape/Kubeletctl), firing only when an artifact names that plane or the operator authorizes | WS1 + WS4 | Confirms the worker-profile + arsenal roadmap beyond web; the "fire only on authorization" gate matches our scope/deny posture. |
| **CyberStrike / Xalgorix** | — | **CWE mapping + PoC-request fields** on the finding schema; **CVSS scoring** in reports | WS5 | Cheap, standards-aligned additions to the evidence-bound finding — makes confirmed findings portable and report-ready. |
| **ScopeWeaver** (`cskwork/scopeweaver`, 1.3k★) — a **deep rename-fork of ARTEX** (same lineage) | AGPL-3.0 | **Approval-audit recording** ("who settled each decision") with CSV/JSON export; **external-agent adapter** (Claude Code/Codex via MCP); **fuzzy_domain** label-based scope matching | WS5 + arsenal | Same codebase as ours, so these are near-drop-in: the audit-export strengthens the approval authority; fuzzy_domain refines scope matching without loosening it. Diff against our tree before lifting. |
| **PentAGI** (`vxcontrol/pentagi`, 37k★) | MIT + EULA (VXControl) | **ChainAST chain-summarization** (context-window mgmt); **execution monitor** (repeated-tool 20 / total-call 40 thresholds) + **Reflector** (after 3 failed attempts); **pgvector** semantic memory | context mgmt + WS5 | Clean-room borrow (MIT, not fork). ChainAST + pgvector make a small-context or hosted-model planner viable; the execution-monitor/Reflector is the *other* answer to "Premature No's" — it forces a rethink instead of looping or quitting. |
| **RedAmon** (`samugit83/redamon`, 4.0k★, v8.0.7, Anthropic Cyber-Verification-approved) | MIT | **CodeFix remediation loop**: AI triage ranks findings → a CodeFix agent (11 code-aware tools) clones the repo, fixes the vuln, and **opens a GitHub PR**. Plus **triage evidence-check** (every quote from the triage model is checked against the evidence it was sent) and a **filtering Docker broker** in front of the host socket | new capability + WS5 + runner hardening | The CodeFix→PR loop is a *net-new capability* ARTEX lacks — closes finding→remediation; big scope, flag as a roadmap item. The triage evidence-check is our moat (evidence-bound) applied at the triage layer — direct WS5 fit. The socket-filtering broker hardens the Docker runner. MIT ⇒ clean-room. |
| **RedAmon** | MIT | **Fireteam mode** — a root agent spawns parallel specialist sub-agents with a member cap and no recursion | WS1 + WS2 | Parallelism model for worker profiles: bounded fan-out of specialists under one planner, which fits our one-authority rule (cap + no recursion keeps the planner sole). |

Cross-checked, lower priority: **NeuroSploit** (cross-model agreement — an
alternative WS5 mechanism to the 3-gate), **Cairn** (findings-graph traversal —
reference only; ARTEX already has the dual-graph), **CyberStrike MCP mode /
Xalgorix MCP mode** (external-agent adapter — already on the list via
ScopeWeaver/PentAGI), **hackingBuddyGPT** (privesc *benchmark* reference for a
local-model story, not a feature).

**HexStrike AI** (`0x4m4/hexstrike-ai`, MIT, 17k★/3.4k forks but only ~63
commits) — recorded as a **positioning foil, not a borrow**. It is an MCP *server*
that external agents drive over 150+ tools, with **none of our moat**: no scope
enforcement, no evidence binding, no sandboxing, and by its own README no auth
(`POST /api/command` runs arbitrary commands; README says "Consider implementing
authentication for production"). It's the clearest example of breadth-without-a-
moat — useful as a tool-coverage reference and a contrast in positioning, nothing
to lift architecturally. Its CVEIntelligenceManager / VulnerabilityCorrelator are
minor reference ideas but we already have the dual-graph.

Flag: upstream `Autumn-27/artex` returned 404 to the reader — may be gone or
renamed; revisit before leaning on it for provenance.

## Local-model hardware tiers

**Key framing: only the planner's model is VRAM-hungry. The rest of KORTEX needs
no GPU.** The platform — Go engine, Postgres, the dual-graph, and the Docker
worker containers running the actual tools (nmap, nuclei, sqlmap, ffuf) — is
CPU/network-bound and runs fine GPU-less (comfortable at ~16–32GB system RAM, a
decent multi-core CPU). A GPU only decides **which LLM roles run locally vs.
hosted**. The three roles differ sharply: the **planner** is heavy (capable model,
much VRAM), while **workers** and the **WS5 verifier** are light (a 7–8B is fine).

Models plug in with no code change: run Ollama/vLLM and add an LLM profile with
`base_url = http://localhost:11434/v1` (OpenAI format). Mix roles — e.g. a hosted
planner + local workers — by giving each role its own profile.

| VRAM | Worker model | Planner viability | Practical role for KORTEX |
|---|---|---|---|
| **None (CPU)** | — (hosted) | — (hosted) | Platform runs fully; all inference hosted. The current homelab-server case. |
| **8GB** | 7–8B (Q4) | No | Dev/test the local-model plumbing + run **local workers**; planner hosted. |
| **16GB** | 7–14B (Q4) | Marginal (14B, simple targets) | Solid local workers + light/experimental planner; serious planner hosted. |
| **24GB** | 14–32B (quantized) | Weak–moderate | Local workers + a usable planner on straightforward web targets. |
| **48GB+** (or 2×24GB) | 70B | Yes | **Fully local / air-gapped** — a capable 70B planner. The differentiator tier. |

Model picks by size: **Qwen2.5 7B/14B Instruct** (best tool-call/JSON reliability
per GB), **Llama 3.1 8B**, **Qwen2.5-Coder 7B** (code-aware/CodeFix tasks). Context
is the real squeeze on small cards, which is exactly what the PentAGI **ChainAST
summarization** borrow is for; small-model false positives are what the **WS5
verifier** catches. The borrows and cheap hardware reinforce each other.

Design rule: keep the model layer **role-pluggable and model-agnostic** so the
same build runs CPU-hosted, mixed, or fully local by config — the air-gapped story
becomes a config flip, not a retrofit.

**Current rig (dev box, Dec 2026):** 8GB GPU running Ollama at
`http://localhost:11434/v1`. Measured (full GPU): **Qwen2.5 7B ≈ 98 tok/s @ 8192
ctx** (the worker pick — plain Instruct, not Coder), **Qwen3 8B ≈ 60 tok/s @ 8192**
(spills ~9% to CPU; backup reasoner). A game is often running and competes for
VRAM, so speeds drop then. Planner stays hosted. A second-hand **16GB card** is
being sourced, which would move the box to the 16GB tier (local 14B, bigger worker
context). See [[artex-dev-environment]] for the full setup.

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
- [x] **M6 / WS5 — V1 (verifier profile plumbing) done** (branch
  `feat/worker-profiles`, commit `02ce3245`): a disabled `role='worker'`
  `verifier` profile seeded by `seedWorkerProfiles` (flag bumped to
  `worker_profiles_seed_v2`), reproduction prompt (v1, ~11.8 KB), bound to the
  base worker's 41 tools. Unit-tested (`TestBuiltinWorkerProfilesCatalog`) and
  **smoke-tested live on the dev stack** — seed fires on recreate, row resolves
  through `SetWorkerProfileValidator` (live per-key DB lookup, no restart to
  enable), profile currently **enabled** on the dev instance. Spec +
  increments in [independent-verifier.md](independent-verifier.md).
- [x] **M6 / WS5 — V1b (independence check) done** (branch `feat/worker-profiles`):
  a verification intent carries `origin_finding` (validated at the planner's
  `add_intent` write path — real finding stored, bogus id dropped with a shadow
  warning); at worker profile resolution the independence invariant is enforced
  (`ExplorationStore.FinderIntentOf` — if the executing intent is itself the
  finding's finder, the specialist profile is dropped and the run degrades to the
  base worker rather than self-verify). Unit + PG-backed tests green; rebuilt
  panel verified live on the dev stack.
- [x] **M6 / WS5 — V2 execution contract done** (branch `feat/worker-profiles`):
  a validated `origin_finding` is linked `derived_from → intent` at `add_intent`,
  so the finding surfaces to the verifier through the existing `intent_references`
  machinery; the verifier prompt directs reading the finding's bound traffic
  (`get_finding_traffic`, the baseline/proof to replay) and re-binding the
  reproduction (`bind_finding_traffic`). Behaviour-neutral (opt-in via
  `origin_finding`). Unit + PG tests green; full agent + db suites green.
- [~] **WS5 — V2 live validation: pipeline proven, behavioural proof blocked by
  the model path (2026-12-28).** On the dev stack a local Juice Shop was scoped
  into a task, two findings were seeded (true login-SQLi + fabricated RCE) and a
  verifier intent injected for each; the engine routed **both to verifier workers
  and dispatched them** (V1/V1b/V2 end-to-end). The worker LLM turns were refused:
  see the platform constraint below. Reproduce-vs-false-positive proof is pending a
  non-OAuth worker LLM (local `Qwen2.5` on `localhost:11434` is the retry).
- [x] **WS5 — behavioural proof on DeepSeek (2026-12-28).** Re-ran the V2 proof on
  a non-OAuth worker model (DeepSeek, profile 3): both verifier workers ran with no
  refusal and returned correct verdicts — true login-SQLi → **reproduced** (admin
  JWT via `' OR 1=1--`, baseline 401 vs attack 200), fabricated RCE →
  **false_positive** (PoC returns HTTP 500 "Unexpected path", no command output).
  Recipe committed: `docs/fork/ws5-verifier-proof.sql` + `.md`.
- [x] **WS5 — auto-dispatch (opt-in) (2026-12-28, branch `feat/worker-profiles`).**
  The engine now auto-creates a verifier intent for each goal-closing finding and
  holds task completion until it reproduces, gated behind the `ws5_auto_dispatch`
  setting (System → Settings → Experimental, default off; needs an enabled
  `verifier` worker profile). `ws5HoldForVerification`/`autoDispatchVerifiers`
  (`server/engine.go`), store queries in `db/exploration.go`, unit-tested
  (`db/ws5_autodispatch_test.go`); build + vet + web tsc green.
- [ ] **WS5 next:** V3 (confirm gate — `confirmed` requires an independent
  `reproduced`) and V4 (attempt bound / Reflector). Live-validate auto-dispatch
  end-to-end on DeepSeek when convenient.
- [!] **Platform constraint — the Claude subscription (OAuth) model path refuses
  offensive turns (2026-12-28).** The dev stack's only LLM profile is
  `claude-oauth`; Anthropic's consumer cyber-safeguard refused goal-decomposition
  **and** worker turns (`stop_reason refusal, category cyber`, on the model and its
  refusal-fallback). This is not ARTEX-specific and not a WS5 issue — **no worker
  (verifier or ordinary pentest) can run offensive content on the OAuth path**.
  ARTEX must run its workers on an Anthropic **API-key** profile (where the
  authorized-pentest system prompt is honoured) or a **local model** (e.g. the
  dev box's `Qwen2.5` at `localhost:11434`, which has no such safeguard). Decide the
  production worker-LLM path before relying on live runs. See the local-model tiers
  above and [independent-verifier.md](independent-verifier.md).
- [x] **Isolated dev-stack tooling** (branch `feat/worker-profiles`): a top-level
  `Makefile` (`make dev-up`/`dev-restart`/`dev-logs`/`dev-psql`/`dev-down`) and a
  README "Isolated Docker dev stack" section bake in the mandatory
  `-p artex-dev --env-file .env.dev` invocation — the default `.env` Postgres
  password differs from `.env.dev`, so the wrong one crash-loops the panel on
  `password authentication failed`.
- [x] **M7 / B1 scaffolded** (branch `feat/worker-profiles`): a Tauri v2 thin
  client in [`desktop/`](../desktop/) — a build-free static launcher (enter a
  local/remote ARTEX URL, TCP reachability test, connect) plus a dependency-light
  Rust backend (`detect_docker`, `probe_server`, config load/save). Spec in
  [desktop-tauri.md](desktop-tauri.md). **Compiles and links clean on the dev box**
  (webkit2gtk-4.1 installed; `cargo check` + `cargo build --release` both green,
  Tauri 2.13.1) — build the target dir on a native fs, see desktop README for the
  NTFS caveat. B2 (OS keychain + isolated panel window + auto-login) and B3
  (stack lifecycle + signed auto-update) are the next desktop phases.
- [x] **Desktop surface rebranded to KORTEX** (branch `feat/worker-profiles`,
  uncommitted): product name, window title, and the UI (title/h1/lead/URL label)
  read **KORTEX**. Internals unchanged — crate name, `com.artex.desktop`
  identifier, and the embedded engine stay ARTEX (surface-only rename).
- [x] **Live-command monitor shipped** in the desktop app (uncommitted): three
  read-only Rust commands (`artex_login`/`artex_tasks`/`artex_activity`, via
  `ureq`) feed a UI console that streams planner/worker activity. Login token is
  held in webview memory only, never written to disk. Default server URL now
  `:18787` (dev) instead of `:8787`.
- [x] **Competitive sweep recorded** (this doc's "Harvested borrows" table +
  memory): CyberStrike, Xalgorix, Dark-Moon, ScopeWeaver, PentAGI verified and
  mapped to workstreams. RedAmon (borrows: CodeFix→PR loop, Fireteam, triage
  evidence-check) and HexStrike AI (positioning foil — breadth without a moat)
  now verified and recorded too. Whole surfaced list is covered.
- [x] **Deployment constraint locked:** the homelab server has **no GPU**, so
  local-model inference is ruled out. KORTEX runs GPU-less (orchestration is
  CPU/IO) and calls a **hosted model** via an LLM profile (`base_url` + `api_key`,
  OpenAI format confirmed in code). This elevates WS8 (egress privacy gateway):
  scrub real IPs/secrets before the prompt leaves the box for the hosted model.
