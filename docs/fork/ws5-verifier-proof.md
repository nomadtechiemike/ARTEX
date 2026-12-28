# WS5 independent-verifier — live proof procedure

How to prove the independent verifier (WS5) end-to-end on the dev stack: seed a
known true finding and a known fabricated one, run a verifier worker against
each, and confirm the verdicts (`reproduced` for the true one, `false_positive`
for the fake). This is the recipe we keep re-deriving — follow it, don't reinvent.

Related: [`independent-verifier.md`](../independent-verifier.md) (design),
[`configuration.md`](configuration.md#worker-profiles-fork) (profiles),
[`runbook.md`](runbook.md) (stack ops). Seed script:
[`ws5-verifier-proof.sql`](ws5-verifier-proof.sql).

## Prerequisites

1. **Dev stack up** (`make dev-up`) and a reachable lab target. We use OWASP
   Juice Shop on the host; containers reach the host via `host.docker.internal`
   (or the host's LAN IP). Confirm from inside the panel container:
   ```bash
   docker exec artex-dev-artex-1 sh -c \
     'wget -qO- http://host.docker.internal:13000/rest/admin/application-version'
   ```
2. **A capable, non-refusing worker LLM profile.** This is the crux — see
   [model path](#model-path-the-crux) below. Point the task's LLM chain at it.
3. A task + exploration to seed into (any task works; we reuse task 6).

## Run it

Seed findings + verifier intents + scope + goalless state (pass your target —
never commit a lab IP):

```bash
docker exec -i artex-dev-postgres-1 psql -U artex -d artex \
  -v exp=6 -v tsk=6 -v target=<HOST:13000> -v scope=<HOST/32> \
  -f - < docs/fork/ws5-verifier-proof.sql
```

Point the task's LLM chain + active profile at the capable model (profile id
from `GET /api/llm/profiles`), then revive the (terminal) task via the admission
path — this starts its loops and the goalless branch dispatches the blocked
verifier intents:

```bash
TOK=$(cat <session-token-file>)   # 245-byte session token; do not echo it
curl -s -H "Authorization: Bearer $TOK" -H 'Content-Type: application/json' \
  -d '{"llm_profile_ids":[<ID>],"active_llm_profile_id":<ID>}' \
  http://127.0.0.1:18787/api/tasks/6/llm
curl -s -H "Authorization: Bearer $TOK" -H 'Content-Type: application/json' \
  -X POST http://127.0.0.1:18787/api/tasks/6/intents/rerun-blocked
```

## Watch it

```bash
make dev-logs | grep -iE 'verifier|verif|reproduc|false_positive|planner|worker'
```

Read the verdicts straight from the graph:

```sql
-- in make dev-psql
select id, state, payload->>'profile' as profile, payload->>'origin_finding' as orig,
       payload->>'verdict' as verdict, left(payload->>'summary',40) as summary
from exploration_nodes where exploration_id=6 and kind='intent' order by id desc;

-- finding verification status the verifier wrote back
select id, verification_status, left(verification_note,80)
from findings where task_id=6;
```

Expect the true finding → `reproduced`/`verified`, the fabricated one →
`false_positive`.

## Model path (the crux)

The whole thing hinges on the worker model, and this is where it has stalled:

| Model | Runs offensive turns? | Capable enough? | Verdict |
| --- | --- | --- | --- |
| `claude-oauth` (Claude **subscription**) | **No** — Anthropic's consumer cyber-safeguard returns `stop_reason: refusal, category: cyber` on offensive turns (this is NOT a VPN/network issue; it's a 200 carrying a refusal) | n/a | blocked at the model |
| Local `Qwen2.5:7B` (Ollama) | Yes (no safeguard) | **No** — looped on `TodoWrite`, never ran baseline→attack→diff | blocked on capability |
| Anthropic **API key** (authorized-pentest prompt honoured) | Yes | Yes | expected to work |
| **DeepSeek** (`deepseek-*`, OpenAI format) | Yes | Yes (V4-class) | the current retest |

So: ARTEX workers that must run offensive content need an **API-key** Anthropic
profile, a capable **local** model, or **DeepSeek** — not the OAuth subscription.

## Gotchas (learned the hard way)

- **Terminal tasks are skipped by boot recovery** (`!isTerminalStatus` guard).
  Restarting the container never restarts a `done`/`failed` task's loops — revive
  via `POST /api/tasks/{id}/intents/rerun-blocked` (calls `admitTask`). This is
  why the seed injects intents as `blocked`.
- **Findings live in `exploration_nodes`** (`kind='finding'`), not the `findings`
  table (that's a projection, often empty) — query nodes to see them.
- **Goalless by design**: deleting the `goal` node stops the planner from running
  (and cancelling the injected intents); the engine's goalless branch dispatches
  them. Don't leave a goal node in, or the planner may clear the intents.
- **A `created` task drives a ~10-min recovery-planner loop** that spends LLM
  quota silently. Pause/cancel stale tasks before walking away; see
  [`runbook.md`](runbook.md).
- `origin_finding` must reference an existing finding node in the same task or
  `add_intent` drops it with a shadow warning and the intent runs as base worker.

## Cleanup

`make dev-nuke` when done (stops the stack + strays). Within the DB, the injected
intents settle on their own; to reset for another round, re-run only the two
verifier-intent INSERTs from the seed script (findings/scope/goalless persist).
