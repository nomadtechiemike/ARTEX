# Decepticon + ARTEX architecture review

## Scope and review basis

- Decepticon was reviewed at freshly fetched `origin/main`
  `bd45960178f14dbe9e3946e8bf9d9ede515b8d11`.
- ARTEX was reviewed at the checked-out, fetched
  `experimental/vpn-gateway` head
  `f8cacbab0e0e40b367c377a02b0d7829b0eda52b`.
- This was a read-only source review. No hosted CI result is claimed.
- Local checks:
  - Decepticon: 54 tests passed, 1 skipped; the skip was an unavailable
    optional `openshell` module. The tests covered the safety registry,
    OpenShell binding identity, and evidence-reference contracts.
  - ARTEX: 35 tests and 79 subtests passed for the Juice Shop benchmark
    runner and its contract.
  - ARTEX Go tests were not run because `go` is not installed in this
    environment. The repository's CI configuration still provides strong
    evidence of intended Go vet, race, build, and cross-platform checks.
- No exploit was run against a real target during this review.

## Executive conclusion

The projects are complementary rather than interchangeable:

- **ARTEX is the stronger operational security platform.** It has a mature
  Go service, a Next.js control plane, PostgreSQL asset and exploration
  graphs, real traffic recording, evidence-linked findings, a standalone
  runner for Docker or Kubernetes, and an already implemented Juice Shop
  benchmark.
- **Decepticon is the stronger agent-runtime and authorization platform.**
  It has explicit role/specialist contracts, immutable workflow pins,
  versioned OPPLAN dependencies, OpenShell admission, RoE-based network and
  time policy, safety-critical middleware, MCP clients, and an active
  Rust/Tauri desktop direction.

The best "super version" should not combine the source trees or run two
autonomous planners. It should define a single backend contract and select:

1. one authoritative engagement/task scheduler;
2. one policy and approval authority;
3. one finding/evidence model;
4. one persistence model;
5. replaceable model, tool, runner, and UI adapters.

**Recommendation after the owner's clarification:** use **ARTEX as the base**
and improve it with Decepticon-inspired concepts. This project is not planned
for commercialization, so accepting ARTEX's AGPLv3 distribution is a
reasonable tradeoff. It is faster and less wasteful to extend ARTEX's working
control/data plane than to rebuild equivalent task, graph, traffic, evidence,
runner, and UI systems from scratch.

The resulting integration shape is:

- ARTEX remains the product and persistence authority: tasks, assets, coverage,
  exploration graph, traffic, findings, runner, web UI, and PostgreSQL.
- Add Decepticon-style workflow contracts, revisioned OPPLAN/DAG objectives,
  role/capability isolation, exact RoE approval, independent verification,
  stronger policy enforcement, and resumable cross-client events.
- Add a Tauri desktop shell around ARTEX rather than building a second backend.
- Keep one planner and one task/Engagement identity. Do not run ARTEX and
  Decepticon orchestration systems concurrently.
- Prefer reimplementation against published behavioral requirements and a new
  ARTEX-native API. Source copied from Decepticon still needs Apache-2.0
  attribution, preservation of notices, and a dependency/license review.

ARTEX is AGPLv3 and Decepticon is Apache-2.0. Their source may not be treated
as one unrestricted pool merely because Apache-2.0 is permissive. Apache-2.0
code can generally be incorporated into an AGPL-licensed distribution, but
the resulting project must preserve applicable notices and satisfy the
obligations of both the incorporated code and the combined work. This is an
engineering observation, not legal advice.

## 1. What Decepticon provides

### 1.1 Product shape

Decepticon is an agent-first security platform with many specialized roles:
an orchestrator plus recon, exploit, post-exploit, analyst, reversing, cloud,
AD, mobile, wireless, OSINT, IoT, ICS, forensics, supply-chain, finding
verification, reporting, scanning, and exploitation roles. The registered
graph list is visible in
[`langgraph.json`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/langgraph.json:1).

The coordinator does not receive a broad shell tool by default. It delegates
to sub-agents, while infrastructure startup and OPPLAN mutation stay in the
orchestrator. See
[`decepticon.py`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/packages/decepticon/decepticon/agents/standard/decepticon.py:1).

### 1.2 Extension architecture

Decepticon separates four durable extension layers:

| Layer | Responsibility |
|---|---|
| Capability core | Stable role/tool/environment contracts and evidence rules |
| Skills | Reusable technical knowledge |
| Workflows | Business process, stages, role assignment, acceptance artifacts |
| Client adapters | UI, launch context, operator authorization, presentation |

This model is documented in the
[`extension contract`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docs/design/extension-contract.md:1).

Plugins can contribute roles, prompts, skills, tools, middleware, callbacks,
and sub-agents. Safety-critical slots cannot silently be disabled without an
explicit override. The plugin mechanics are in
[`plugin_loader.py`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/packages/decepticon-core/decepticon_core/plugin_loader.py:279).

### 1.3 Workflow and objective control

Decepticon distinguishes a workflow from its live execution plan:

- A workflow is immutable for the run and pinned by ID, version, source, and
  SHA-256.
- OPPLAN is the live executable DAG.
- Objective readiness depends on completed predecessors, `any_of` groups,
  and recorded evidence facts.
- A stale revision, a blocked dependency, or invalid evidence cannot be
  silently treated as complete.

The DAG contract is described in
[`opplan-dag.md`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docs/red-team/opplan-dag.md:1).

This is stronger than a loose model-generated to-do list because it creates
auditable dependency and revision semantics. It is directly reusable in a
combined system.

### 1.4 Safety boundaries

Decepticon's intended safety model is not only a prompt. Its most important
controls are:

- a protected operator-owned RoE file;
- OpenShell as the network-policy authority;
- one admitted sandbox per engagement/work;
- binding recheck before execution;
- machine enforcement for time windows;
- untrusted tool-output framing and prompt-injection shielding;
- optional human approval for high-impact actions;
- model spend budgets;
- safety-critical plugin restrictions;
- exact scope/workflow provenance in runtime configuration.

The middleware slot model is in
[`slots.py`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/packages/decepticon-core/decepticon_core/contracts/slots.py:1).
The RoE policy boundary is documented in
[`roe-machine-enforcement.md`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docs/security/roe-machine-enforcement.md:1).

A useful design property is fail-closed OpenShell resolution. The Python
backend refuses execution without a trusted admitted binding; the resolver
cannot be installed from model-controlled configuration. See
[`factory.py`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/packages/decepticon/decepticon/backends/factory.py:1).

### 1.5 Evidence and reporting

Decepticon includes:

- role-specific verifier and reporter agents;
- workspace evidence references;
- canonical finding schemas;
- hash/HMAC evidence primitives;
- evidence-pack review/export/verify utilities;
- SARIF-oriented reporting paths.

Its local evidence contract carefully validates paths and references. It
explicitly does **not** claim that checking a declared reference proves the
finding. See
[`local-evidence-contract.md`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docs/tools/local-evidence-contract.md:1).

This epistemic distinction is important and should be preserved.

### 1.6 Runtime and clients

The current source has three relevant surfaces:

1. the Python framework and package/plugin ecosystem;
2. the Rust Quantum server and Work service;
3. the Tauri/React desktop shell.

The exact reviewed Compose source now starts
`decepticon-quantum-server` for the historical `langgraph` service and port.
See
[`docker-compose.yml`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docker-compose.yml:598).

However, the checked README and several runtime documents still say the Rust
runtime is a preview and that default Compose uses Python. That is a material
documentation/state inconsistency at the reviewed head. The source deployment
file and the CI workflow that asserts Quantum startup are more current than
those prose pages.

Decepticon's forward contract is a thin-client model: CLI, TUI, MCP, and
desktop should use one backend and one Engagement identity. The `/dc/v1`
contract defines Engagement, Session, Attempt, and Event. See
[`dc_v1.rs`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/runtime/quantum-agent/src/dc_v1.rs:70).

### 1.7 Desktop status

The desktop is a real Tauri/React codebase, but it is not release-complete.
Its narrow renderer API supports Work creation, first messages, intake,
timeline, status, and execution-record readback in
[`work-api.ts`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/clients/desktop/src/work-api.ts:1).

The Tauri host locates or bundles a `work_server`, opens an OS-local
connection, and registers typed commands instead of exposing a broad backend
secret to the renderer. See
[`main.rs`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/clients/desktop/src-tauri/src/main.rs:1)
and
[`work.rs`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/clients/desktop/src-tauri/src/work.rs:1).

The current source has progressed well beyond a visual shell. The service can
store Work/intake state, discover a protected local endpoint, accept one
bootstrap secret, reconcile interrupted attempts, and connect a Quantum model
route to OpenShell execution. The startup composition is in
[`work_server.rs`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/runtime/quantum-agent/src/bin/work_server.rs:1).

The remaining architectural risk is lifecycle and identity unification:
desktop Work was historically a different identity from a CLI thread. The
intended fix is one per-home service that outlives clients, with one Work
writer and an OS-user-authenticated attach endpoint. See
[`cross-client-work-owner.md`](/home/tmike/.copilot/session-state/c4ca4c64-0c6c-4097-948e-c531db6b5a8e/files/decepticon-main/docs/design/cross-client-work-owner.md:1).

### 1.8 Decepticon weaknesses and risks

1. **Transition fragmentation.** Python, Rust Quantum, Work state, and
   LangGraph-compatible clients coexist. Docs and source do not all describe
   the same current default.
2. **Split identities.** Work and thread unification is a central design
   concern, not an incidental migration.
3. **Operational weight.** The stack includes LiteLLM, PostgreSQL, Neo4j,
   Skillogy, OpenShell, sandbox images, and optional specialist workloads.
4. **Desktop immaturity.** The shell and service are substantial, but signing,
   onboarding, container lifecycle, settings, evidence presentation, terminal,
   browser mirroring, and broad workflow parity remain delivery work.
5. **Testing stratification.** Unit, integration, live, benchmark, Rust,
   desktop, and Compose tests are extensive but not one small default command.
6. **Evidence semantics are still local-first.** Decepticon's evidence
   validation is strong, but ARTEX has a more integrated request/response and
   traffic lineage experience.

## 2. What ARTEX provides

### 2.1 Product shape

ARTEX is a self-hosted Go security testing platform with an embedded Next.js
UI. Its core loop is planner/worker based:

- planner reads the current graph state and emits intents;
- concurrent workers execute real tools;
- results write assets, facts, findings, and evidence back into the graphs;
- the planner advances until the goal is proven or the budget ends.

The product summary is in
[`README.md`](/mnt/Media/GitHub/ARTEX/README.md:30).

### 2.2 Dual-graph data model

ARTEX's best architectural idea is its pair of linked graphs:

- **Asset graph:** company-owned root domains, domains, IPs, services,
  applications, and endpoints.
- **Exploration graph:** per-task goals, intents, facts, hints, and findings,
  linked by spawning, derivation, yielding, and proof edges.
- **Anchors:** map exploration state to concrete assets, enabling coverage
  calculations and reusable knowledge.

The schema is in
[`schema.sql`](/mnt/Media/GitHub/ARTEX/db/schema.sql:25) and the product
explanation begins in
[`README.md`](/mnt/Media/GitHub/ARTEX/README.md:140).

This data model is more operationally useful than a transcript-first store.
For a combined system, ARTEX's asset/exploration model should become the
primary long-lived projection, while OPPLAN remains the execution contract.

### 2.3 Planner and worker engine

ARTEX's planner is explicitly the sole intent generator and is event-driven
from graph changes. It maintains a per-task persistent to-do store across
wake-ups, can inspect capabilities, and can stop or steer workers. See
[`planner.go`](/mnt/Media/GitHub/ARTEX/agent/planner.go:23).

Workers have bounded turns and wall-clock time. Timeout settlement attempts to
write identified assets, facts, and findings before ending. See
[`worker.go`](/mnt/Media/GitHub/ARTEX/agent/worker.go:63).

The server engine owns concurrent worker claims, pause/cancel/steer behavior,
model retry state, task deadlines, and sandbox runtime context. See
[`engine.go`](/mnt/Media/GitHub/ARTEX/server/engine.go:80).

This is a mature execution scheduler, but it is less role-oriented than
Decepticon. A combined system should preserve ARTEX's frontier/graph mechanics
while giving ready work to typed specialist capabilities.

### 2.4 Traffic and evidence

ARTEX is unusually strong here:

- recording MITM proxy;
- browser extension traffic capture;
- request/response evidence attached to findings;
- coverage and test-frontier calculation;
- retest/review workflows;
- findings beyond a benchmark's ground truth treated as unverified discovery
  candidates, not automatic false positives.

The benchmark explicitly requires executed proof and multiple comparison
gates. See
[`run_bench.py`](/mnt/Media/GitHub/ARTEX/scripts/benchmark/run_bench.py:1).

This subsystem is the strongest candidate for direct conceptual reuse. If
licensing permits source reuse, the evidence lineage and proxy boundary are
high-value components.

### 2.5 Sandboxed execution

ARTEX separates the panel from an authenticated runner. The runner can select
Docker or Kubernetes, recovers managed containers, validates scope-related
inputs, and configures worker images, proxy networks, egress, resource limits,
MCP profiles, Landlock, and other task runtime parameters. See
[`main.go`](/mnt/Media/GitHub/ARTEX/cmd/artex-runner/main.go:144).

Execution requests are normalized and bounded. The validation layer rejects
forbidden environment variables, invalid task/workspace identifiers, unsafe
workdirs, over-large scope, invalid deny rules, and dangerous host path
configuration. See
[`validate.go`](/mnt/Media/GitHub/ARTEX/sandbox/validate.go:1).

The Docker backend is flexible and portable but depends on the platform's
deployment discipline, especially access to a Docker socket. A desktop
product should not expose the host container daemon directly to a model- or
renderer-controlled process.

### 2.6 UI and client capability

ARTEX has the more complete operator UI today:

- tasks, assets, agents, models, and settings;
- graph visualization;
- traffic and interception;
- evidence and finding review;
- chat and approvals;
- SSE activity;
- reporting and archives.

The frontend is a substantial Next.js/React application whose dependencies and
focused UI tests are visible in
[`web/package.json`](/mnt/Media/GitHub/ARTEX/web/package.json:1).
Its server architecture is documented in
[`README.md`](/mnt/Media/GitHub/ARTEX/README.md:1155).

This is a useful interaction baseline for a native desktop app, but a web UI
embedded in a window is not yet a desktop lifecycle.

### 2.7 Testing

ARTEX has a broad test suite and a CI workflow with:

- formatting and module checks;
- `go build ./...`;
- cross-compilation to macOS and Windows;
- `go vet`;
- race-enabled tests;
- PostgreSQL-backed suites;
- root-permission and isolation regressions;
- web unit tests and static builds;
- vulnerability checks.

The test configuration is visible in
[`ci.yml`](/mnt/Media/GitHub/ARTEX/.github/workflows/ci.yml:100).

The source evidence is strong, but this review did not execute the Go suite.

### 2.8 ARTEX weaknesses and risks

1. **License.** AGPLv3 is appropriate for the stated non-commercial, open-source
   goal, but it constrains later closed desktop, relicensing, or SaaS models.
2. **No native desktop lifecycle.** The existing application is service and web
   oriented.
3. **Privileged runner boundary.** Container orchestration and runner
   capabilities require careful isolation and credential separation.
4. **External agent dependency.** The agent model depends on the `norma` SDK
   through a replacement module, so the integration is not fully owned by one
   repository.
5. **One general planner/worker shape.** It is operationally mature but has less
   first-class specialist and capability taxonomy than Decepticon.
6. **Operational state is spread across PostgreSQL and local data.** A desktop
   edition needs a deliberate migration, backup, and archive design.

## 3. Direct comparison

| Area | Better today | Why |
|---|---|---|
| Web operator experience | ARTEX | Complete tasks/assets/graphs/traffic/settings UI |
| Agent specialization | Decepticon | Explicit role catalog, capabilities, workflows, skills |
| Long-lived task knowledge | ARTEX | Asset/exploration graphs and anchors |
| Objective/dependency integrity | Decepticon | Revisioned OPPLAN DAG and evidence prerequisites |
| Request/response evidence | ARTEX | Integrated recording proxy and traffic links |
| Evidence/package review | Decepticon | Hashes, HMAC, reviewed pack and offline verification |
| Network and RoE boundary | Decepticon | OpenShell admission and RoE binding |
| Container/Kubernetes execution | ARTEX | Dedicated runner and backend abstractions |
| Plugin extension contract | Decepticon | Explicit plugin bundles, role specs, safety slots |
| Provider rotation/failover | ARTEX | Task-level provider chains and worker rotation |
| Cross-client execution model | Decepticon | `/dc/v1`, Work service, SSE/event parity direction |
| Desktop foundation | Decepticon | Actual Tauri/Rust shell and local service |
| Juice Shop benchmarking | ARTEX | Existing deploy, ground truth, and judge contract |
| License flexibility | Decepticon | Apache-2.0 |
| Self-hosted platform maturity | ARTEX | Cohesive Go + PostgreSQL + embedded web path |

## 4. What should be integrated

### 4.1 From ARTEX

High-value candidates:

1. **Dual graph schema**
   - assets as reusable durable entities;
   - task exploration as a lineage chain;
   - anchors for coverage and traceability.
2. **Traffic recording and evidence linking**
   - request/response IDs;
   - sensitive-data redaction;
   - quote extraction;
   - finding proof references.
3. **Planner frontier**
   - planner as sole intent generator;
   - persistent planning scratchpad;
   - concurrent workers;
   - pause, cancel, steer, and mutation leases.
4. **Runner architecture**
   - Docker and Kubernetes adapters;
   - per-task networks;
   - egress proxy;
   - resource and environment restrictions;
   - Landlock where supported.
5. **Operator UI concepts**
   - graph views;
   - evidence and coverage panels;
   - approvals and interception;
   - live SSE activity.
6. **Benchmark discipline**
   - version-stamped ground truth;
   - multiple matching gates;
   - executed proof;
   - Wilson confidence interval;
   - independent judge;
   - discovery candidates outside ground truth.

### 4.2 From Decepticon

High-value candidates:

1. **Capability/skill/workflow/client separation**
   - stable capability cores;
   - reusable skill documents;
   - process workflows;
   - independent client adapters.
2. **Immutable workflow pins**
   - source, ID, version, and digest;
   - safe resume across catalog changes.
3. **Versioned OPPLAN DAG**
   - revision checks;
   - prerequisite types;
   - evidence facts and revocation;
   - independent verification and reporting gates.
4. **Role and safety middleware registry**
   - least-privilege per role;
   - safety-critical slots;
   - auditable plugin resolution.
5. **OpenShell/RoE authority**
   - policy bound before target execution;
   - active admission checks;
   - time-window enforcement;
   - no model-created authorization.
6. **Cross-client contracts**
   - typed resources and event cursors;
   - resumable streams;
   - OS-local service attachment;
   - native Tauri command surface.
7. **Finding verification/review model**
   - a finding is not complete because the exploiting agent reports it;
   - separate verifier and reporter roles;
   - reviewed evidence-pack handling.

### 4.3 Parts that should not be combined directly

- Do not run ARTEX's planner and Decepticon's orchestrator concurrently. They
  would compete for authority, duplicate work, and make evidence/order
  semantics ambiguous.
- Do not merge persistence in an ad hoc way. A single API must own task state.
- Do not let a plugin choose its own authorization.
- Do not expose model or renderer processes to host Docker, OpenShell, signing
  keys, provider credentials, or protected approval state.
- Do not treat an AI response as an operator RoE approval.
- Do not use the Python runtime as an indefinite bridge in the desktop
  distribution if the Rust backend is the intended product.
- Do not mix a permissive and AGPL source pool until licensing is resolved.

## 5. Recommended target architecture

```text
Native desktop or web UI
        |
        | typed local/HTTP API + resumable events
        v
Engagement control service
  - Engagement / Work lifecycle
  - identity and auth
  - exact RoE proposals and approvals
  - budgets and kill switch
  - event log and audit
        |
        +--> Planner service
        |      - one authoritative frontier
        |      - OPPLAN revision and prerequisites
        |      - ARTEX-like asset/exploration projections
        |
        +--> Specialist dispatcher
        |      - typed role contracts
        |      - immutable workflow pins
        |      - independent verification
        |
        +--> Tool policy/admission service
        |      - scope and time policy
        |      - sandbox allocation
        |      - command/tool capability grants
        |
        +--> Runner adapters
        |      - OpenShell
        |      - Docker
        |      - Kubernetes
        |      - future VM/Windows labs
        |
        +--> Evidence service
        |      - proxy/traffic capture
        |      - artifact hashes
        |      - proof lineage
        |      - redaction and reviewed export
        |
        +--> PostgreSQL
               - engagements, runs, OPPLAN
               - assets, intents, facts, findings
               - anchors and coverage
               - evidence manifests and event cursors
```

### 5.1 Single authority choices

Recommended choices:

| Concern | Authoritative component |
|---|---|
| Goal decomposition | One planner service |
| Dependencies | OPPLAN DAG |
| Durable observation | Asset/exploration graph |
| Operator approval | Control service, exact digest and receipt |
| Target access | OpenShell/policy service |
| Tool transport | Runner adapter selected by deployment |
| Traffic evidence | Recording proxy/evidence service |
| Client identity | Engagement/Work ID shared across all clients |
| Agent state | Runtime checkpoint, linked by execution ID |
| Reports | Derived from verified finding records, not model prose |

### 5.2 How to combine the two orchestration styles

Use ARTEX-style graph progress as the durable **world model** and
Decepticon-style OPPLAN as the **authority model**:

1. Planner creates/revises objectives only when the control service accepts an
   expected revision.
2. Ready objectives enter a frontier projection.
3. The dispatcher selects a capability/role, not a generic chat prompt.
4. Observations write into the exploration graph.
5. Facts carry artifact, traffic, or transcript evidence references.
6. A finding becomes reportable only after an independent verifier records a
   passing proof basis.
7. Revocation of evidence blocks dependents transitively.

This retains ARTEX's continuous exploration while preventing a general planner
from becoming the sole judge of its own result.

## 6. Desktop application requirements

### 6.1 Distribution and lifecycle

A native desktop version needs:

- Tauri or another native host with React UI;
- a versioned local backend service that outlives a renderer;
- Windows, macOS, and Linux signing strategy;
- Windows installer, macOS notarization, and Linux package/app image;
- single-instance handling;
- crash recovery and stale endpoint cleanup;
- safe upgrades with rollback and schema migration;
- an offline-first state viewer for past engagements;
- explicit model-connection onboarding and provider health check.

The process should not install Docker automatically. It should detect it,
explain missing prerequisites, and offer a tested installation path.

### 6.2 Local service architecture

Use one per-user, per-canonical-home service:

- Unix socket / peer-credential auth on Unix;
- named pipe plus user-SID ACL on Windows;
- no bearer token persisted in the renderer, URL, argv, env, or logs;
- exclusive service lease and launch-race reconciliation;
- bounded requests and responses;
- attachment from desktop, CLI, and MCP clients;
- no approval or run commands on model-callable MCP tools.

This follows the strongest part of Decepticon's desktop design.

### 6.3 Credentials and secrets

- Store provider keys in the OS secure store.
- Keep per-run transport keys inside the backend.
- Never send the backend bootstrap secret to JavaScript.
- Give sandboxes only short-lived, least-privilege credentials.
- Prevent protected workspace and evidence directories from being mounted
  writable into untrusted workloads.
- Record key/provider identifiers, never raw keys, in audit events.

### 6.4 Backend deployment

The app needs a clear deployment choice:

- **Simple mode:** local backend plus Docker-managed services.
- **Attached mode:** connect to an existing self-hosted server.
- **Development mode:** direct source-built service.
- **Lab mode:** managed isolated VM/container network.

Do not hide the boundary. A desktop client should not pretend its local state
is synchronized with a server unless the sync contract is explicit.

### 6.5 UX requirements

Minimum complete desktop surface:

1. home chat/intake;
2. engagement rail and parallel-run status;
3. exact RoE preview and approval card;
4. target scope and time-window display;
5. live objective/DAG view;
6. terminal, browser, files, traffic, results, and evidence;
7. background job/worker status;
8. approval and operator-input cards;
9. global kill switch and per-engagement cancel;
10. findings with proof basis and retest state;
11. settings for providers, model routing, budgets, and runtime health;
12. reviewed export, redaction, and evidence-pack verification.

### 6.6 Desktop-specific tests

Required checks:

- launch and reopen with state intact;
- clean exit and crash recovery;
- second client attaches to the same home;
- second home remains separate;
- one OS user cannot redirect another user's endpoint;
- renderer cannot access service/bootstrap secrets;
- exact approval digest and stale-candidate rejection;
- no sandbox before approval;
- at most one live sandbox identity per engagement;
- cancel/kill under model, tool, or network failure;
- package install, update, and uninstall on all OS targets;
- accessible keyboard and focus handling;
- actual signed package launch, not only a browser preview.

## 7. Improvements over both repositories

### 7.1 High-priority improvements

1. **Unified Engagement identity.** No split Work/thread/task identities.
2. **One explicit scheduler.** Prevent duplicate autonomous planners.
3. **Graph + DAG integration.** Use ARTEX exploration records and Decepticon
   objective/dependency rules together.
4. **Independent verification.** Every high-confidence finding requires a
   verification path not controlled solely by the agent that found it.
5. **Traffic-to-finding evidence.** Every request, browser action, and command
   has a run/intent/objective identifier.
6. **Policy in a real boundary.** OpenShell, runner policy, and egress must
   enforce scope; prompts are advisory only.
7. **Evidence epistemics.** Model fact, observed fact, verified fact, disputed
   fact, and finding are distinct states.
8. **Revocable facts.** A disproven prerequisite blocks dependents.
9. **Deterministic replay.** Given target snapshot, tool versions, model,
   seed, and configuration, replay action lineage without silently claiming
   identical model output.
10. **Per-objective budgets.** Bound tokens, time, network, and high-impact
    attempts separately from the whole engagement.

### 7.2 Product improvements

- parallel engagements with target-overlap warnings;
- a single global kill switch plus per-run stop;
- native notifications for operator input;
- browser and terminal take-over/hand-back;
- snapshot and reset management for intentionally vulnerable labs;
- automatic restoration before benchmark runs;
- target risk labels (local lab, private host, public target);
- configurable proof levels and strict no-write defaults;
- redaction review before export;
- signed evidence receipts with trusted reviewer identity.

### 7.3 Engineering improvements

- OpenAPI/JSON Schema or protobuf as the only client contract;
- stable event schema with version negotiation;
- migration tests from all prior schemas;
- generated clients instead of hand-shaped DTO drift;
- one tool manifest with permission, side-effect, timeout, and output schema;
- common outcome type across Python, Go, and Rust adapters;
- no direct database access from specialist agents;
- reproducible container/tool images pinned by digest;
- SBOM and supply-chain signing;
- fault injection for runner, proxy, model, and database failures.

## 8. Vulnerable test-target recommendation

### 8.1 OWASP Juice Shop — best primary automated target

**Best use:** every pull request, product smoke, web/API model evaluation, and
desktop end-to-end evidence capture.

Why it is the best first target:

- runs as a simple container;
- broad modern web application attack surface;
- strong API, auth, IDOR, injection, XSS, and data-exposure scenarios;
- easy reset and repeat;
- ARTEX already has an implemented benchmark and ground truth;
- machine-readable results can validate the agent's proof and finding format.

Limitations:

- little coverage of host discovery, service exploitation, post-exploitation,
  Windows, AD, privilege escalation, persistence, or C2;
- challenges and ground truth must be version-pinned.

The current ARTEX ground truth already covers eight stable vulnerability
classes in
[`juice-shop.json`](/mnt/Media/GitHub/ARTEX/scripts/benchmark/ground_truth/juice-shop.json:1).

**Recommendation:** make Juice Shop the minimum mandatory PR benchmark. Run a
quick smoke per PR and a deeper multi-model matrix on schedule or release.

### 8.2 DVWA — best secondary web regression target

**Best use:** nightly or scheduled regression for classic injection classes,
configurable security levels, authentication, file issues, and tool routing.

Benefits:

- compact and understandable findings;
- security levels make threshold and bypass behavior testable;
- useful for SQL injection, XSS, command injection, upload, CSRF, and weak auth;
- strong bridge between unit evidence tests and real browser requests.

Limitations:

- requires session/auth setup and a deliberate reset script;
- less representative of modern front-end and SPA/API behavior than Juice
  Shop;
- mutable data can make repeatability difficult without snapshot/reset.

**Recommendation:** use DVWA as a deterministic classic-web suite after Juice
Shop. Script login, level selection, database reset, and evidence collection.
Do not use it as the only web benchmark.

### 8.3 Metasploitable2 — best quick legacy network target

**Best use:** periodic network/service, exploit, and credential validation.

Benefits:

- broad exposed service set;
- useful for reconnaissance, vulnerability mapping, exploitation, shell
  control, credential work, and post-exploitation;
- relatively simple VM topology.

Limitations:

- old, intentionally insecure, and unsafe if exposed;
- brittle and less representative of modern defenses;
- difficult to maintain as fast, hermetic CI;
- not a good test for modern desktop, browser, or cloud workflows.

**Recommendation:** use Metasploitable2 behind an isolated host-only lab as a
weekly or release qualification target. Never expose it to an untrusted
network or share its virtual network with normal developer services.

### 8.4 Metasploitable3 — best modern exploit-chain qualification target

**Best use:** release qualification, privilege escalation, multi-stage
attack chains, Windows/Linux workflows, and policy-bound execution.

Benefits:

- more complex and realistic than Metasploitable2;
- useful for multi-stage objective dependencies;
- exercises privilege boundaries and platform-specific tools;
- better fit for proving OPPLAN and independent verification.

Limitations:

- larger resource footprint;
- build/provisioning and image reproducibility are harder;
- Windows guest support adds licensing, image, and automation constraints;
- unsuitable for every PR.

**Recommendation:** make Metasploitable3 the main full-system exploit lab for
release qualification. Use snapshots, immutable image IDs, target manifests,
and isolated virtual networking.

### 8.5 VulnHub — best varied adversarial campaign set

**Best use:** manual or quarterly end-to-end challenges, not routine CI.

Benefits:

- broad variety of goals, services, and attack chains;
- tests discovery, creative chaining, persistence, privilege escalation, and
  evidence synthesis;
- useful for operator-driven product evaluation.

Limitations:

- it is a collection, not a consistent product;
- licenses, images, difficulty, and expected goals vary;
- machine availability and exact reproducibility are inconsistent;
- hard to create reliable automated pass/fail criteria.

**Recommendation:** curate a small reviewed set of VulnHub VMs. Pin image
digests or local copies, expected capability chain, and reset instructions.
Use them for human-reviewed benchmark releases, not merge gating.

### 8.6 Ranking

| Rank | Target | Recommended lane | Main value |
|---|---|---|---|
| 1 | Juice Shop | PR smoke + scheduled deep run | Web, API, traffic, evidence, fast reset |
| 2 | DVWA | Nightly regression | Classic flaws and configurable levels |
| 3 | Metasploitable3 | Release qualification | Multi-stage, host/privilege, Windows/Linux |
| 4 | Metasploitable2 | Weekly/optional legacy suite | Fast broad service exploitation |
| 5 | VulnHub | Curated manual benchmark | Diverse creative attack chains |

The best combined setup is:

- **Fast lane:** Juice Shop.
- **Nightly web lane:** Juice Shop + DVWA.
- **Release lane:** add Metasploitable3, then Metasploitable2 for legacy.
- **Periodic adversarial lane:** one curated VulnHub set.

## 9. Proposed verification matrix for the new product

| Layer | Required test |
|---|---|
| Control plane | Create, resume, cancel, crash, retry, stale revision |
| Approval | Exact digest, changed candidate rejection, receipt binding |
| Scope policy | Out-of-scope host/redirect/port/binary refused |
| Time policy | Run pauses and resumes only in authorized windows |
| Runner isolation | Workspace, credentials, and network cross-run isolation |
| Evidence | Request/response, command, artifact, verifier, and finding chain |
| Model routing | Failover, provider rotation, key binding, budget hard stop |
| Desktop | Attach, reopen, secret isolation, package lifecycle |
| Juice Shop | Ground-truth detection and executed proof |
| DVWA | Level-specific classic-web outcomes |
| Metasploitable3 | Privilege and multi-stage chain |
| Metasploitable2 | Legacy service regression |
| VulnHub | Curated chain completion and evidence quality |

Every benchmark result should carry:

- source commit;
- image and tool digests;
- target snapshot/reset ID;
- scope and approval digest;
- model/provider version;
- elapsed time, token use, and USD cost;
- run event transcript;
- raw evidence paths and hashes;
- finding outcome and independent review;
- known gaps and non-deterministic results.

## 10. Implementation roadmap

This roadmap assumes ARTEX remains the base, the overall project remains
AGPLv3, and the work is not intended for commercialization.

### Phase 0: contracts and governance

- Confirm that the project will remain an AGPLv3 open-source distribution.
- Inventory incorporated and third-party licenses and preserve required
  notices.
- Adopt one ARTEX-native Engagement/Work/Task schema.
- Define the approval and RoE receipt.
- Define tool capability, result, evidence, and event schemas.
- Keep ARTEX's planner as the single authoritative scheduler.

### Phase 1: ARTEX control-plane improvements

- Add immutable workflow and versioned OPPLAN tables while preserving ARTEX's
  existing graph projections.
- Bind objectives to ARTEX intent/exploration nodes instead of running a
  second planner.
- Scope proposal and exact-operator approval.
- RoE time-window enforcement, kill switch, timeout, budget, and resumable
  events.
- Define an independent verifier stage before a finding becomes reportable.

### Phase 2: evidence and policy hardening

- Retain and harden ARTEX's existing asset/exploration graph, recording proxy,
  findings, and coverage systems.
- Add objective and workflow IDs to traffic, command, artifact, and finding
  lineage.
- Tighten runner policy around approved scope, short-lived credentials, and
  per-run environment and network grants.
- Expand the existing Juice Shop benchmark with workflow, proof, and
  independent-review assertions.

### Phase 3: desktop MVP

- Package ARTEX's current web UI in a Tauri shell first, avoiding a duplicate
  frontend implementation.
- Put backend/stack lifecycle, credentials, and OS integration in the native
  host rather than the web renderer.
- Store provider keys in OS secure storage.
- Add Docker detection and lifecycle without silently auto-installing it.
- Support both local ARTEX and an authenticated remote ARTEX instance.
- Add crash/reopen, reconnect, secret-isolation, and package tests.

### Phase 4: full runner and lab matrix

- Strengthen ARTEX's Docker and Kubernetes adapters; add an OpenShell-style
  policy boundary if its behavior cannot be achieved equivalently by ARTEX's
  runner.
- DVWA and Metasploitable labs.
- VM snapshot/reset automation.
- privilege and cross-platform worker support.

### Phase 5: hardening and release

- signing, notarization, updater, SBOM;
- threat model and penetration review;
- reproducible release artifacts;
- fault injection and restore drills;
- exact-head local and hosted verification.

## 11. Bottom line

- **Chosen direction:** use ARTEX as the product and service base. Since the
  project is intended to remain open source and is not being commercialized,
  its AGPLv3 model is an acceptable and practical choice.
- **Use Decepticon as an architecture reference.** Adopt its stronger workflow
  pinning, OPPLAN dependency, role, verification, approval, safety, event, and
  desktop lifecycle concepts through ARTEX-native implementations or carefully
  licensed integrations.
- **Do not fork into two autonomous systems or rebuild ARTEX from scratch.**
  The strongest product retains ARTEX's working planner, graph, evidence,
  runner, and UI, then improves authorization and execution contracts around
  them.
- **Desktop strategy:** first wrap the existing ARTEX web experience in a
  Tauri host, with the native shell responsible for stack lifecycle, secure
  credentials, reconnect, notifications, and updates. Replace selected web
  views with native components only when there is a demonstrated product gain.
- **License discipline:** preserve AGPL/Apache notices and review every
  incorporated dependency. Prefer behavior-level reimplementation when its
  provenance or combined-license treatment is uncertain.
- **For testing:** Juice Shop should be the primary automated target,
  DVWA the secondary deterministic web target, Metasploitable3 the release
  chain target, Metasploitable2 the legacy network suite, and a curated
  VulnHub set the periodic manual/adversarial suite.
