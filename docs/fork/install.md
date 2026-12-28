# Install — this fork

Three paths, depending on what you are doing:

- **[Local dev / test stack](#local-dev-stack)** — what we use day to day. One
  command, isolated from anything else on the host, loopback ports `18787/18788`.
- **[Production Compose](#production-compose)** — the normal self-hosted deploy;
  see the top-level [`INSTALL.md`](../../INSTALL.md) for the full matrix.
- **[The Claude bridge sidecar](#claude-bridge-sidecar)** — required only for the
  `claude-oauth` subscription provider.

Both Compose paths **build from this checkout** (not upstream's `ghcr.io` images),
so the `claude-bridge` sidecar and this fork's database migrations are included.

---

## Local dev stack

The dev stack runs under a dedicated Compose project (`artex-dev`) and the dev env
file (`.env.dev`), so it shares no port, volume, network or data directory with
any other ARTEX instance on the host. Host ports are moved to **`18787`** (panel)
and **`18788`** (recording proxy), both loopback-only. Its data/keys live under
`~/.artex-dev/` (on ext4, so root-ownership for the isolation self-test sticks —
the repo lives on an NTFS mount where it would not).

The invocation is baked into the `Makefile` so it is never retyped:

```bash
make dev-up        # start the stack (panel on 127.0.0.1:18787)
make dev-restart   # rebuild the artex image from this checkout + recreate the
                   # panel (picks up Go/web changes and re-runs seeds/migrations)
make dev-logs      # follow the panel log
make dev-ps        # show the dev containers
make dev-psql      # psql shell on the dev database
make dev-down      # stop + remove the stack (the named Postgres volume is kept)
make help          # list all dev targets
```

`make dev-restart` is the one to run after pulling code or finishing a merge: it
rebuilds the image and recreates the panel, which runs `db.Open` and applies
**both** migration tracks (upstream's `schema_migrations` and the fork's
`fork_schema_migrations`) against the existing dev database.

Prerequisites: Docker Engine 24+ with Compose v2 + Buildx. The first build
compiles the Go binary, the embedded Next.js panel and the `claude-bridge`
sidecar, so it takes a few minutes.

> `.env.dev`, `keys-dev/` and `docker-compose.dev.yml` overrides are gitignored
> and hold local secrets — never commit them. See [`configuration.md`](configuration.md).

### Optional overlays

Extra `docker-compose.*.yml` files layer onto the base stack (egress proxy
tuning, GHCR images, SELinux, etc.). Add them to the invocation with more `-f`
flags. (The experimental worker-egress VPN overlay was removed from this branch;
the proven mechanism still lives on the `experimental/vpn-gateway` branch if a
future external engagement needs source-IP hiding — see that branch's history.)

---

## Production Compose

The full install matrix (Docker Compose, the interactive `./install.sh`, and a
source build) is documented in the top-level [`INSTALL.md`](../../INSTALL.md).
The fork-specific points:

- **Build from this repo** — do not pull upstream's `ghcr.io/baarai/artex`
  images if you want the subscription bridge or the fork migrations.
- Set `POSTGRES_PASSWORD` and `ARTEX_RUNNER_TOKEN` (`openssl rand -hex 32`) in
  `.env`; Compose refuses to start without the runner token.
- **Do not** put `CLAUDE_CODE_OAUTH_TOKEN` in `.env` — subscription tokens are
  stored only inside encrypted LLM profiles in the web UI and are scrubbed from
  the startup environment. See [`configuration.md`](configuration.md#llm-credentials).

The web console starts **without** LLM credentials, so you log in first and then
configure either a `claude-oauth` profile or a standard API key in the UI.

---

## Claude bridge sidecar

The `claude-oauth` provider needs the Node sidecar that drives the Claude Agent
SDK and the Claude Code CLI binary.

- **Docker deployments** build and install it automatically (`/app/claude-bridge`)
  — nothing extra to do.
- **Source builds** compile it once with Node.js 22+:

  ```bash
  cd sidecar/claude-bridge
  npm ci
  npm run build
  ```

  At runtime ARTEX looks for the sidecar next to the `artex` binary
  (`claude-bridge/`, `sidecar/claude-bridge/`, `../sidecar/claude-bridge/`) and
  launches `dist/main.js` with `node` from `PATH`.

Full setup, credential-isolation guarantees and the model picker are in
[`docs/claude-oauth.md`](../claude-oauth.md); the sidecar wire protocol is in
[`sidecar/claude-bridge/PROTOCOL.md`](../../sidecar/claude-bridge/PROTOCOL.md).
