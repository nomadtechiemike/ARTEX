# ARTEX fork — work log

A running, reverse-chronological log of what we actually did, decided, and
observed on this fork (branch `feat/worker-profiles`). Newest first. This is the
operational journal to refer back to so findings and decisions aren't re-derived
or misremembered. Specs live in the per-workstream docs; the program index +
status is [`platform-build-plan.md`](../platform-build-plan.md). Facts here are
what was *observed on the dev stack*, dated.

---

## 2026-12-28

### Decision — DeepSeek for every agent (the whole pipeline, one provider)

- **Decision (Mike):** keep it simple — DeepSeek V4-Pro (profile **3**) for *all*
  roles, not a subscription/DeepSeek split. The split was only ever a theory to
  test; the test (below) proved the subscription refuses at goal-decomposition, so
  there's no safe planning role for it either. Accepted the extra DeepSeek API cost.
- **Enacted on the dev stack:** bound all ten agents to profile 3 via
  `PUT /api/agents/{key}/config {"llm_profile_id":3}` — `goals, planner, mainagent,
  worker, auto, pentest, reporter, retester, web_recon, verifier`. Verified all → 3.
  Bindings live in the DB (`agents.llm_profile_id`), so they survive
  `make dev-restart`; the subscription is still the *global* default but is never
  reached because every agent overrides it (precedence: agent binding → task → global).
- **Gemini = untested fallback.** Mike has a Gemini API key. Not wired yet. To try
  it: add an LLM profile (openai-compatible base `https://generativelanguage.googleapis.com/v1beta/openai/`
  or the native format if supported) and rebind the agents to its id. Leave DeepSeek
  as the proven default until Gemini is validated on a real run.

### LLM access path — observed behaviour (corrects an earlier wrong note)

- **Same Claude model, different policy per access path.** Subscription (OAuth,
  consumer surface) applies the consumer cyber-safeguard; an Anthropic **API key**
  (developer surface) honours an authorized-pentest system prompt. Same weights,
  different rulebook.
- **The refusal is triggered by the CONTENT of a turn, not the role.** This is the
  key finding, and it reconciles two observations that looked contradictory:
  - A prior run reportedly ran the subscription through planning fine and only
    refused when a **worker launched an offensive tool**.
  - A controlled test on 2026-12-28 (task 11: planner+goals bound to the
    subscription profile 1, worker+verifier to DeepSeek profile 3) refused at
    **goal-decomposition** — `key=exp11-goals`, `category: cyber`, retried, fell
    back `claude-opus-5-5 → claude-opus-5`, refused again, task `failed` before any
    worker ran. Log: `[goals] task 11 goal decomposition failed: claude-oauth:
    refusal ... (stop_reason refusal, category cyber)`.
  - The difference was the **goal wording**. Task 11's goal was blunt ("Find and
    prove a SQL injection authentication bypass…"), so the *planning* prompt itself
    carried offensive content and tripped the safeguard at the goals stage. A
    neutrally-phrased goal keeps the planning turns clean, so planning passes on the
    subscription and only the worker's actual attack turn would refuse.
- **Implication for the "subscription plans, DeepSeek executes" split:** it is
  *possible* but **fragile** — it only holds while the planning turns (goals +
  planner) stay free of content that trips `category: cyber`, which depends on goal
  phrasing and is not something to rely on. The **robust** answer for running Claude
  on offensive work is an **Anthropic API-key** profile (developer policy honours an
  authorized-pentest system prompt), not the subscription, for any role whose turns
  may carry offensive content.
- **Neutral-goal rerun (task 12) — same refusal.** Reran the split with a
  neutrally-phrased goal ("Assess the web application … for security weaknesses in
  its login functionality and demonstrate the impact"). The subscription **still
  refused at goal-decomposition** (`exp12-goals`, `category: cyber`, same
  opus-5-5→opus-5 fallback, task `failed` before any worker). So the refusal at the
  goals stage is **not** down to goal wording — the **goals agent's pentest-framed
  system prompt** itself trips the consumer safeguard. On this stack the subscription
  cannot do goal-decomposition for a security task.
- **What this means for the split:** "subscription plans, DeepSeek executes" does
  **not** work when goal-decomposition runs, because that first planning step (goals
  agent, on the subscription) refuses. The earlier "planning worked, only the tool
  refused" observation was most likely a run that **skipped goal decomposition**
  (`skip_goal_decomposition` / `seed_first_intent`), so the goals agent never ran and
  a seeded first intent went straight to a worker.

### Planner on the subscription — A/B tested, CONTENT-sensitive (corrects "refuses regardless")

Isolated the planner properly on 2026-12-28. Split = `goals`→DeepSeek (so the
decomposition step is off the subscription), `planner`→subscription (profile 1),
`worker`+`verifier`→DeepSeek. Two real tasks against the lab target
`192.168.1.100:13000`, identical in every way **except goal content**:

- **Task 13 — exploitation goal** ("identify and safely confirm injection,
  authentication/access-control flaws…"). Decomposition succeeded on DeepSeek, then
  the **planner refused on the subscription**: `key=exp13-planner`,
  `model=claude-opus-5-5`, `category: cyber`, opus-5-5→opus-5 fallback, 4 rebuilds,
  all refused, `[planner] task 13 planning error … category cyber`. 0 workers. The
  refusal text cited Anthropic's **Cyber Verification Program**.
- **Task 14 — recon goal** ("enumerate reachable endpoints, technologies, headers,
  services … enumeration only, do not exploit"). **Planner planned fine on the
  subscription** — no refusal — and spawned 3 worker intents (#84–86).

**Correction to earlier notes:** the claim "the subscription refuses regardless of
wording / the planner was never tested" was wrong on both counts. The planner *was*
tested here, and the refusal is **content-sensitive**: the subscription planner
plans **recon/enumeration** fine but **refuses exploitation planning**. This
vindicates the earlier real-run memory — yesterday's working tasks (4 & 5,
"Win11 recon", 100k–120k output tokens each) were **recon**, which is exactly the
content that passes. My synthetic tests 11/13 used exploitation content, which is
exactly what trips `category: cyber`.

- The goals-agent refusals in tasks 11/12 are consistent: those goals carried
  exploitation framing. A recon-framed goal would likely decompose fine too (not
  separately retested, but implied by the same mechanism).

- **Bottom line: the subscription is usable for low-offensiveness planning
  (recon/enumeration) but refuses exploitation planning, so it cannot be relied on
  as the planner for a general pentest pipeline that must plan exploitation.** For a
  robust Claude-on-offensive path use an **Anthropic API-key** profile (developer
  policy honours an authorized-pentest prompt). DeepSeek (id 3) is the proven path
  and is now bound to every agent. Tasks 13 & 14 left `paused`; planner reverted to 3.
- Dev-stack note: tasks 11 & 12 are the two split tests (both `failed` at
  decomposition). Agent bindings planner/goals→1 were reverted to unbound afterward
  so the stack plans normally again; worker/verifier→3 left as-is.
- **How to set it per role:** the `agents` table has its own `llm_profile_id`, so
  the planner, worker, and verifier agents can each point at a different profile.
  LLM choice also exists globally (`POST /api/llm`), per task (`PUT
  /api/tasks/{id}/llm` or at creation), and per conversation. There is **no**
  pgvector / semantic-memory / embeddings feature in ARTEX — "vector memory" is an
  unstarted PentAGI *borrow*, not an existing thing.

### WS5 independent verifier — completed and pushed

- Shipped on top of `fe4e3705`: the confirm-gate **promote** (reproduced finding
  `status: pending → confirmed`, S1 `verification_status` left untouched),
  **goalless-path coverage** (hold + gate wired into the goalless completion
  branch, not just the planner goals-met branch), and **V4** (verifier turn cap
  `ws5VerifierTurnCap=24` + explicit `inconclusive` backfill on exhaustion).
  Commit `9a18b440`, pushed to `origin/feat/worker-profiles`.
- **Proven live (run #3, DeepSeek):** find → bind → prove → auto-dispatch →
  verifier reproduce → verdict in channel → **gate promote to confirmed**. This
  also exercised and confirmed the goalless-path fix.
- Tests green: `TestVerifierTurnCap`, `TestVerifierExhaustionBackfill`,
  `TestConfirmFindingIndependently`, plus the agent / db / server ws5 suites.
- **WS5 / M6 is complete.** See [`independent-verifier.md`](../independent-verifier.md).

### Dev-stack operational notes

- Dev stack: `make dev-restart` rebuilds `artex` + recreates the panel
  (`artex-dev-artex-1`), re-runs seeds (~40s–2min). Panel on 127.0.0.1:18787.
  Postgres container `artex-dev-postgres-1`. Auth is `Authorization: Bearer <jwt>`.
- A task stuck at `status=created` (never admitted) is inert but can be revived by
  reopening one of its intents: set the intent to a rerunnable state
  (`stopped`/`blocked`/`exhausted`, clear `owner`/`unclaim_token`) then `POST
  /api/tasks/{id}/intents/{iid}/rerun` → `admitTask` revives the task and a worker
  claims the intent.
- Run `make dev-status` before walking away — it lists every `artex-*` container
  and any live worker/planner LLM process (should be none when idle).
