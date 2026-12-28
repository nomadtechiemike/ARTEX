# Independent verifier stage — workstream 5 spec

**Principle restated:** a finding is not proven by its own finder. Before a
vulnerability is presented as `confirmed`, an actor *other than the worker that
found it* must independently reproduce it, and the reproduction must be bound to
evidence. Anything that cannot be reproduced is marked for review, never dressed
up as confirmed.

This is the direct answer to the "Premature No's / brittle guardrails" critique
and the highest-leverage borrow from the competitive sweep (CyberStrike, Xalgorix,
RedAmon, PentAGI — see [the borrow table](platform-build-plan.md)).

## Why this is mostly config, not a rewrite

ARTEX already has the parts; WS5 wires them into an *independent* gate. What
exists today:

- **Finding statuses already in use:** `suspected`, `unverified`, `reproduced`,
  `confirmed`, `verified`, `false_positive`, `dismissed` (grep of `db/ server/
  agent/`). The vocabulary for a verification lifecycle is already there.
- **An evidence-binding report agent** already runs *after* `report_finding`:
  it binds traffic to a finding with roles **baseline / proof / verification /
  supporting** via `bind_finding_traffic` (`agent/finding_workflow.go`). That is
  already the shape of a baseline→attack→diff proof.
- **The moat gate already exists:** an `unverified` finding "stays unverified and
  cannot prove a goal" (`findingBindingOffReportFindingNote`). Goal-closure is
  already conditioned on verification state.
- **A finding-status approval rule is already seeded** (`seedFindingStatusApproval
  Rule`, `db/db.go`) — status transitions are already a governed surface.

So the gap is narrow and specific:
1. The reproduction is run by the **finder itself** today (or the report agent on
   its behalf). WS5 makes it an **independent actor** with no stake in the result.
2. There is no hard rule that **`confirmed` requires an independent reproduction**;
   WS5 adds that gate.
3. The baseline→attack→diff method is implicit in the traffic roles; WS5 makes it
   the **explicit reproduction protocol**.

## Design

### The verifier actor

A `role='worker'` specialist **verifier profile** (reuses the WS1 worker-profile
machinery — same seam as `web_recon`). It is dispatched by the planner like any
intent, but with two invariants the ordinary worker lacks:

- **Independence:** the verifier intent for finding *F* must not be routed to the
  same worker instance/agent that produced *F*. Enforced where the profile is
  resolved — a verifier intent carries the origin finder id and refuses to run if
  it matches the executing agent.
- **Read-to-reproduce, not re-discover:** the verifier's job is to reproduce one
  specific claim, not to go hunting. Its prompt and budget are scoped to that one
  finding; it may not add intents, widen scope, or report *new* findings (it hands
  anything incidental back as a hint, per existing `add_task_hint` flow).

### The reproduction protocol (CyberStrike 3-gate, mapped to existing roles)

For an HTTP finding the verifier runs three bound requests and records each with
the role it already has in `bind_finding_traffic`:

1. **baseline** — the benign/normal request (role `baseline`).
2. **attack** — the exploit request from the finding's PoC (role `proof`).
3. **diff** — assert the attack response differs from baseline in the way the
   finding claims (role `verification`). The *diff itself* is the proof.

For non-HTTP / no-capture findings (TCP, command-only), the verifier re-runs the
PoC command and compares output to the claimed effect, binding textual evidence
with the reason stated — mirroring the report agent's existing TCP fallback. No
re-probing to force packet capture.

### Outcomes → status

| Verifier result | New finding status | Can prove a goal? |
|---|---|---|
| Reproduced, diff matches the claim | `reproduced` → eligible for `confirmed` | yes |
| Ran but inconclusive / can't settle | `unverified` (held for review) | no |
| Reproduced the *opposite* (claim fails) | `false_positive` | no |

**Gate:** a finding may not reach `confirmed`/`verified` on the finder's word
alone — it needs a `reproduced` result from an independent verifier run (added as
a condition in the existing finding-status approval rule, so the governance
surface is reused, not duplicated).

### Borrows folded in

- **CyberStrike** — the baseline→attack→diff gates (the reproduction protocol).
- **Xalgorix** — the separate-actor architecture ("inconclusive flagged for
  review, never presented as confirmed" = the `unverified` outcome above).
- **RedAmon** — triage evidence-check: every claim the verifier makes is checked
  against the evidence it was given, not the model's assertion.
- **PentAGI (execution-monitor / Reflector)** — if the verifier loops or fails to
  reproduce after a bounded number of attempts, it stops and returns `unverified`
  with the reason, rather than thrashing or quitting silently. This is also the
  mechanism that keeps a *weak local model* honest — the gate catches its false
  positives.

## Why it matters more with local models

A 7–8B local worker produces more false positives and more premature "no"s. The
independent verifier is what makes a cheaper/local worker tier *trustworthy*: the
finder can be fast and fallible because nothing it reports is `confirmed` until an
independent pass reproduces it against bound evidence. WS5 and the local-model
tiers reinforce each other.

## Increments (each default-neutral, mergeable)

1. **V1 — verifier profile (plumbing). ✅ Done** (commit `02ce3245`). Seeds a
   disabled `role='worker'` verifier profile (like `web_recon`), with the same 41
   tool bindings as the base worker and the reproduction prompt (v1, ~11.8 KB).
   Behavior-neutral until enabled. Unit-tested (`TestBuiltinWorkerProfilesCatalog`)
   and smoke-tested live on the dev stack: the `worker_profiles_seed_v2` flag
   fires the seed, the row resolves through `SetWorkerProfileValidator`
   (live per-key DB lookup, no restart needed to enable), and the profile is
   currently **enabled** on the dev instance.
1b. **V1b — independence check. ✅ Done.** A verification intent carries
   `origin_finding` (the finding id to reproduce), validated at the planner's
   `add_intent` write path — a real finding is stored on the payload, a bogus id
   is dropped with a shadow warning (never fails the intent). At worker profile
   resolution the independence invariant is enforced: if the executing intent is
   itself the finder of that finding (`ExplorationStore.FinderIntentOf`), the
   specialist profile is dropped and the run degrades to the base worker rather
   than self-verify. Structurally this can't happen in the normal intent graph (a
   verifier intent is a fresh node that has yielded nothing), so it's a defensive
   guard against any future dispatch path that reused the finder intent. Unit-
   tested (`FinderIntentOf`, `verifierOriginFinding`, `independentOfFinder`,
   `TestAddIntentOriginFinding`) and the rebuilt panel verified live on the dev
   stack. The *origin finding → verifier's reproduction context* wiring (surfacing
   the finding's recorded evidence to the verifier run) is V2's job.
2. **V2 — reproduction protocol.**
   - **Execution contract ✅ Done.** A validated `origin_finding` is linked
     `derived_from → intent` at the `add_intent` write path, so the finding
     surfaces to the verifier run through the existing `intent_references`
     machinery (no parallel evidence path). The verifier prompt now directs the
     run to read the finding's `node_detail` + its bound traffic via
     `get_finding_traffic` (the original baseline/proof to replay) and to re-bind
     the reproduction with `bind_finding_traffic` roles (baseline/proof/
     verification). Behaviour-neutral: only an intent that opts in via
     `origin_finding` is affected. Unit + PG tests (`TestAddIntentOriginFinding`
     asserts the finding surfaces as an intent reference; catalog test pins the
     evidence-replay contract in the prompt).
   - **Live validation — pipeline proven; behavioural proof blocked by the model
     path (2026-12-28).** On the dev stack: a local OWASP Juice Shop was stood up,
     a task was scoped to it, and **two findings were seeded** (one true — the
     `/rest/user/login` SQLi auth bypass; one fabricated — a non-existent
     `/rest/admin/exec` RCE) with a **verifier intent injected for each**. The
     engine routed both intents to **verifier** workers and dispatched them — V1
     routing, V1b origin, and V2 evidence-surfacing all executed end-to-end. The
     **worker LLM turns were refused**, however: the stack's only LLM profile is
     the Claude **subscription (OAuth)** path, whose consumer cyber-safeguard
     refuses offensive-security turns (it refused goal-decomposition and both
     verifier runs, on the model and its fallback), so both intents ended
     `blocked`/`model_error` with no reproduction verdict. **This is a model-path
     constraint, not a WS5 defect, and it is platform-wide** — no worker (verifier
     or ordinary) can run offensive turns on the OAuth path. ARTEX expects an
     Anthropic **API-key** profile (authorized-pentest system prompt honoured) or a
     **local model**.
   - **Local-model live run — pipeline fully proven, verdict blocked by model
     capability (2026-12-28).** The verifier intents were re-run against the same
     two seeded findings on a **local `Qwen2.5:7B` (Ollama)** profile, reachable
     after opening the model path end-to-end (Ollama bound to `0.0.0.0`, the LAN
     host:port added to `ARTEX_LLM_PRIVATE_ENDPOINTS`, and a scoped `ufw` rule for
     the Docker bridge → host:11434). **The full WS5 chain executed live with no
     refusal:** both intents were routed to independent `verifier` workers (V1),
     each carried its `origin_finding` (V1b) with the finding surfaced via
     `derived_from` (V2), and the local model ran real agentic turns (~90+ LLM
     calls, all HTTP 200). **But `Qwen2.5:7B` is too weak for the tool-heavy
     reproduction protocol:** both workers looped on `TodoWrite` (95 calls each,
     hallucinating unrelated todos — "analyze the binary with Ghidra" against a web
     SQLi finding) and issued **zero** `http_request` / `get_finding_traffic` /
     `bind_finding_traffic` calls — they never ran baseline→attack→diff, so no
     `reproduced` / `false_positive` verdict was produced, and without an attempt
     cap the runs looped until cancelled. This is exactly the failure mode the spec
     predicts ("a 7–8B local worker produces more false positives and premature
     no's") and the direct motivation for **V4 (attempt bound / Reflector)**: a weak
     worker must be *contained* (return `unverified` with reason) rather than thrash.
     **Net: the plumbing is proven end-to-end on a non-refusing path; the
     reproduce-vs-false-positive behavioural verdict needs either a more capable
     worker model (a larger local model, or an Anthropic API-key profile) or V4 to
     make the weak-model outcome meaningful.**
   - **Auto-dispatch ✅ Done (opt-in).** When the `ws5_auto_dispatch` setting is on
     (System → Settings → Experimental) and an enabled `verifier` worker profile
     exists, the engine creates a verifier intent for every goal-closing finding
     (a finding that is the source of a `proves` edge to a goal) and **holds task
     completion** until those reproductions settle — the task stays running, a
     worker claims the verifier intent, and a later round completes once it is
     done. Off by default, so single-actor flows are unchanged; it never alters a
     goal's proven state (that is V3). Engine: `ws5HoldForVerification` /
     `autoDispatchVerifiers` (`server/engine.go`) on the planner's goals-met
     branch; store queries `GoalClosingFindingsWithoutVerifier` /
     `OpenVerifierIntentCount` (`db/exploration.go`). The independence invariant
     holds by construction (a fresh intent ≠ the finder) with the worker's own
     check as backstop. Operator-triggered verification for non-goal-closing
     findings stays available via `add_intent` with `origin_finding`.
3. **V3 — the confirm gate. ✅ Done (opt-in).** When the `ws5_confirm_gate`
   setting is on (System → Settings → Experimental), a goal-closing finding is
   not presented as confirmed on its finder's word alone. At task completion
   (after the auto-dispatch hold releases, so the verifier verdicts are final) the
   gate acts per goal-closing finding on the recorded reproduction:
   - **not independently reproduced** → a would-be-`verified` finding is held back
     to `unverified` (`DB.HoldFindingUnverified`), with the reason in its note;
   - **independently reproduced** (completed `reproduced` verdict + negative
     control) → the finding's triage `status` is promoted to `confirmed`
     (`DB.ConfirmFindingIndependently`, status axis only — `verification_status`,
     the S1 machine receipt, is deliberately left untouched so the two axes stay
     separate; it promotes only a `pending` finding, never overriding an operator
     disposition).
   The task still completes either way — the clean-room philosophy (visible,
   settled, nobody waits). Default-off, so single-actor flows are unchanged.
   - **The decision is a pure, unit-tested function, not a trusted model pass.**
     Modelled on the borrowed source repos — RedAmon's `score_model.is_proven` /
     `agent_vulnerability.promotion_decision` and Xalgorix's "not confirmed →
     leads, never confirmed", both of which make the confirm decision a pure
     function over recorded state and unit-test *that* with fixtures. ARTEX's
     `db.ConfirmGateDecision` (`db/ws5_confirm_gate.go`) **fails closed**: the only
     confirming outcome is a *completed* retest with a *reproduced* verdict backed
     by a *negative control*; every other state (none, in-flight, failed/stopped,
     inconclusive/fixed, or reproduced-without-control) holds the finding
     unverified with a named reason. Proven by a RedAmon-style fixture table
     (`TestConfirmGateDecision`, `TestConfirmGateFailsClosedExhaustive`) plus a
     PG test of the state query and downgrade write (`TestGoalClosingFindings\
     ConfirmState`, `TestHoldFindingUnverified`) — no live target or model needed
     for the gate's correctness.
   - **Verdict store: the retest channel.** The gate reads the independent
     reproduction from `finding_retests` (the same channel operator retests and
     clean-room re-verification already use), mapped exploration-node → findings
     row → best retest (`ExplorationStore.GoalClosingFindingsConfirmState`). The
     downgrade is `DB.HoldFindingUnverified`, which moves only a currently
     `verified` finding to `unverified` and preserves its POE/report/evidence and
     human disposition. Engine: `ws5ApplyConfirmGate` (`server/engine.go`),
     behind `settingWS5ConfirmGate` (`server/manager.go`, default off), wired into
     **both** completion paths — the planner's goals-met branch and the goalless
     settle branch (`HasOpenGoal`==false, frontier drained). The goalless path
     matters for auto-dispatch: a task with a met goal and a goal-closing finding
     injected directly has no open goals, so it reaches `done` through the goalless
     branch, not a planner round. Each path runs `ws5HoldForVerification` first
     (dispatch + hold while a reproduction is unsettled) and the gate second, so
     neither bypasses verification.
   - **Relationship to clean-room and auto-dispatch.** The gate is orthogonal to
     `ws5_auto_dispatch`: it reads whatever the retest channel holds, so a finding
     independently retested by **any** means — an operator-launched retest, the
     clean-room re-verification (`ARTEX_CLEAN_ROOM_RETEST`), or (next increment) a
     WS5 auto-dispatched verifier that records its verdict into the channel —
     satisfies it. Turned on **without** any retest feeding the channel, every
     goal-closing finding is held `unverified` (correct but strict): the gate and
     a verdict-producing path are meant to be enabled together.
   - **Input path (the bridge) ✅ Done.** The auto-dispatched verifier *worker*
     now records its verdict into `finding_retests`, so auto-dispatch + the gate
     are end-to-end. The retest tools are bound to the `retester` *conversation*
     agent and a worker intent has no conversation, so the bridge keys the record
     on the worker's **run context** instead. The verifier gets its own
     purpose-framed tool, **`record_reproduction_verdict`** (not the shared
     `record_finding_retest_result`), because a first live run showed a verifier
     declining the shared tool as "for retest sessions"; the dedicated tool
     resolves the finding from the running intent's `origin_finding`
     (`ExplorationStore.OriginFindingOfIntent`, V1b/V2) and writes a completed,
     immutable row via `DB.RecordVerifierReproduction` (verdict
     `reproduced`/`inconclusive` — never `fixed`; a `reproduced` verdict still
     requires a negative control; a looping worker's repeat call is a no-op, so it
     cannot spam the channel). A tool argument can never redirect the verdict onto
     another finding — ownership is the server-owned origin, mirroring the
     conversation-keyed retester path. The tool is bound to the `verifier` profile
     only at startup (`seedVerifierVerdictTool`, one-shot flag
     `ws5_verifier_verdict_tool_v1`, which also unbinds the shared retest tool from
     the verifier); the shared conclusion contract is factored into
     `validateRetestConclusion` (reused by both record paths), and the verifier
     prompt directs the run to record its verdict through this tool as the final
     step (with `inconclusive` on exhaustion). `record_finding_retest_result` keeps
     a run-context fallback so a verifier that still reaches for it is routed to the
     same writer. Server: `recordVerifierReproduction`, `verifierVerdictTool`
     (`server/finding_retests.go`). Proven by
     `TestVerifierReproductionBridge` (origin resolves, a reproduced verdict flips
     the gate to confirmed, idempotent dedup, `fixed`/no-control refused,
     inconclusive holds) plus the retester/clean-room regression over the
     refactored validation.
   - **Live-validated end-to-end on DeepSeek (2026-12-28).** Two organic goal-tasks
     against a lab Juice Shop (`ws5_auto_dispatch` + `ws5_confirm_gate` both on):
     a worker organically found the login SQLi, bound proof/verification traffic,
     the planner proved the goal, **auto-dispatch created the verifier intent and
     held completion**, and the verifier independently reproduced it (baseline 401
     vs attack 200 admin JWT, with a negative control). The first run exposed a
     tool-framing bug — the verifier reasoned the shared
     `record_finding_retest_result` was "for retest sessions" and recorded a plain
     fact instead, so the gate (fail-closed) held the finding. Fixed with a
     dedicated, verifier-framed tool **`record_reproduction_verdict`** (bound to
     the verifier profile only, same `finding_retests` writer); the second run then
     recorded `reproduced` through the channel. That run also showed the gate was
     downgrade-only (an independently-reproduced finding still read `pending`),
     which is why the promote (`ConfirmFindingIndependently`) was added.
   - **Promote proven live end-to-end (2026-12-28, run #3).** With the DeepSeek
     verdict `reproduced` (+ negative control) in the channel for a goal-closing
     Juice Shop login-SQLi finding, the task completed through the **goalless**
     branch and `ws5ApplyConfirmGate` promoted the finding `pending → confirmed`
     (log: `[ws5] task 10 confirm gate confirmed independently-reproduced finding
     3`). The finding's `verification_status` stayed `unverified` (S1 untouched) —
     the two axes stayed separate exactly as designed. This run also exposed and
     fixed the completion-path gap: before, only the planner goals-met branch ran
     the gate, so an auto-dispatch task that completed via the goalless branch
     bypassed it. Full live chain now proven: find → bind → prove → auto-dispatch →
     verifier reproduce → verdict in channel → **gate promote to confirmed**.
4. **V4 — attempt bound / Reflector. ✅ Done.** ARTEX already had PentAGI's
   graceful-shutdown structure (the SDK turn/time budget drives a wrap-up round,
   `settleWrapUpPrompt` — the equivalent of PentAGI's reflector window), and the
   confirm gate already *fails closed* on a missing verdict, so "unverified on
   exhaustion" was already the outcome. V4 adds the two genuinely-missing pieces:
   - **Bounded verifier attempts.** A verification run is clamped to a turn ceiling
     (`ws5VerifierTurnCap=24`, modelled on PentAGI's
     `maxLimitedAgentChainIterations=20` plus headroom) even when the base worker
     cap is unlimited: `verifierTurnCap(profileKey, base)` in
     `agent/worker_profile.go`, applied where the SDK `MaxTurns` is set in
     `agent/worker.go`. This stops a weak local model thrashing (the observed ~95-
     turn loop) on a short, focused replay. Unit-tested (`TestVerifierTurnCap`).
   - **Explicit inconclusive on exhaustion.** When a verifier intent reaches any
     terminal state (exhausted turns/time, blocked, stopped) having recorded *no*
     verdict, the engine backfills a definite `inconclusive` into the channel with
     the terminal state as the reason — so the gate reads a real negative instead of
     inferring one from an absent row, and the audit trail shows the verifier ran
     and gave up. `DB.RecordVerifierExhaustion` (guarded: a no-op when any verdict
     already exists, idempotent across reruns) called from the intent-settlement
     path via `Engine.ws5RecordVerifierExhaustion` (`server/engine.go`); a no-op for
     any non-verifier intent. PG-tested (`TestVerifierExhaustionBackfill`:
     backfills when empty, idempotent, never overwrites a recorded verdict).
     (PentAGI reference thresholds, from `backend/pkg/providers/performer.go`:
     `maxLimitedAgentChainIterations=20`, `maxReflectorCallsPerChain=3`, a graceful-
     shutdown window of `maxAgentShutdownIterations=3`, plus repeated-tool-call
     detection — the cap and the graceful wrap-up are the parts ARTEX adopts.)

## Open questions

- Does the planner dispatch the verifier automatically on every new finding, or
  only for findings that would close a goal? (Lean: auto for goal-closing
  findings, operator-configurable for all.)
- Where exactly does the independence check live — profile resolution
  (`SetWorkerProfileValidator` path) or intent dispatch? (Lean: dispatch, so the
  origin-finder id travels with the intent.)
- Reuse the `web_recon` seeding pattern verbatim for the verifier profile seed.
