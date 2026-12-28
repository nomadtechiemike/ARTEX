# Operations runbook & discovery log

A living record of how our dev/test setup is wired, the commands to drive it, and
the non-obvious things we've learned the hard way. Add a dated entry to the
[discovery log](#discovery-log) whenever something surprises you — that's the
point of this file.

## Container inventory

What *should* be running when the dev stack is up (project `artex-dev`):

| Container | Image | Role | Notes |
| --- | --- | --- | --- |
| `artex-dev-artex-1` | `artex:local` | Panel + engine | Serves `127.0.0.1:18787`, proxy `:18788` |
| `artex-dev-postgres-1` | `postgres:16-alpine` | Database | Named volume; survives `dev-down` |
| `artex-dev-artex-runner-1` | `artex-runner:local` | Sandbox runner | Spawns per-task worker containers |

Transient, created by the runner during a task and **meant to be reaped** when
the task ends: `artex-worker-N` (`artex-worker:local`). If any linger after a
task is done/stopped, they're leftovers — safe to `docker rm -f`.

Not part of the stack (don't confuse them for ARTEX): `juice-shop` (lab target),
`open-webui`, and anything else on the host.

## Driving the stack

```bash
make dev-up        # start
make dev-restart   # rebuild artex image from checkout + recreate panel (runs migrations)
make dev-logs      # follow panel log
make dev-ps        # list dev containers
make dev-psql      # psql on the dev DB
make dev-down      # stop + remove (DB volume kept)
make dev-status    # EVERY artex container (incl. strays) + any live worker LLM processes
make dev-nuke      # full teardown: dev-down + remove all stray artex containers, then verify
```

> **The panel does NOT show docker containers** — `system/` covers agents, LLM,
> intercept, logs, tools, etc., but nothing at the infra level. So a stray
> container (or a recovery-planner loop burning LLM quota) is invisible in the
> UI. `make dev-status` is the real "is anything left running?" check; run it
> before you walk away. `make dev-nuke` guarantees a clean stop.

Full invocation (when a Makefile target doesn't cover it):

```bash
docker compose -p artex-dev --env-file .env.dev \
  -f docker-compose.yml -f docker-compose.dev.yml <cmd>
```

### Clean shutdown / "stop everything ARTEX"

```bash
make dev-nuke     # dev-down + remove stray workers/vpn/testpg + verify none left
make dev-status   # confirm: "clean — nothing ARTEX running" + "none" live LLM procs
```

`make dev-down` alone only removes containers in its own compose project.
Containers started by a now-deleted overlay, or stray worker sandboxes, are
**not** in that project — `dev-nuke` removes them by name (see the VPN-orphan
entry below).

### Check migrations applied (both tracks)

```bash
make dev-psql   # then:
select count(*) from schema_migrations;        -- upstream track
select count(*) from fork_schema_migrations;   -- fork track
```

### Pausing / stopping a task

The real control path (updates the in-memory engine, not just the DB row) is
`POST /api/tasks/{id}/control` with `{"action":"pause"|"resume"|"cancel"}`.
Editing the `tasks` row directly in psql will **not** take effect until the
engine reloads. To stop a task's LLM spend reliably, pause it via the API or
bring the stack down.

---

## Discovery log

Newest first. One entry per thing learned; keep it short and concrete.

### 2026-12-28 — `created` tasks drive a ~10-min recovery-planner loop (watch LLM spend)

A task left in status `created` (queued but never dispatched) is **not** inert.
On panel boot and then on a ~10-minute cycle, the engine runs a *recovery*
planner on it (`[planner] task N planning… (trigger: recovery)`), and each cycle
spins up a full planner LLM run via the configured provider. On a `claude-oauth`
profile that means real subscription quota (~100k+ input tokens/run, mostly
cached) spent silently on tasks nobody is watching.
**Lesson:** after a dev session, don't just walk away with the stack up — stale
`created` tasks keep planning. `make dev-down`, or pause/cancel the tasks via the
control API. `trigger: recovery` in the log = engine-internal, not a client.

### 2026-12-28 — `unless-stopped` containers outlive their deleted compose files

The old VPN overlay (`docker-compose.vpn.yml`, `docker-compose.vpn-panel.yml`)
created `artex-vpn-gateway`/`artex-vpn-route` with `restart: unless-stopped`.
After we deleted those overlay files, the containers kept being resurrected by
the Docker daemon on every restart — and **no `docker compose` command managed
them anymore**, because their config files were gone. `docker compose down`
didn't touch them.
**Lesson:** remove orphans explicitly by name (`docker rm -f <name>`); deleting a
compose file does not stop the containers it created. Check for strays with
`docker ps -a --filter name=artex`.

### 2026-12-28 — worker sandboxes aren't always reaped

Worker containers (`artex-worker-N`) from abandoned/never-completed tasks can sit
running for hours (`Restart=no`, so they don't resurrect, but they don't clean
up either). Clear them with the stray-sandbox command above.
