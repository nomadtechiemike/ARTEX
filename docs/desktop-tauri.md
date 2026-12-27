# KORTEX desktop (Tauri) — workstream 6 spec

> **Status note (Dec 2026):** shipped as M7/B1. The surface is branded **KORTEX**
> (product name, window, launcher UI); internals stay ARTEX (`com.artex.desktop`
> identifier, crate, embedded engine). Beyond the B1 launcher, a **live-command
> monitor** has been added — read-only Rust commands stream planner/worker
> activity into a console; the default server URL is the dev port `:18787`.

A native desktop shell over the existing ARTEX panel, built with Tauri v2. The
goal is a **thin client**: one window that connects to a local or remote ARTEX
server and shows the panel the server already serves. We do not fork or
reimplement the panel, and we do not run a second backend.

This is the clean-room ARTEX equivalent of Decepticon's Tauri/React desktop,
adapted to ARTEX's architecture (a Go server that already serves the panel and
owns auth, persistence and scope enforcement). See
[platform-build-plan.md](platform-build-plan.md) workstream 6 / milestone M7.

## Why a thin client (not a bundled UI)

ARTEX already ships the panel from the Go binary and handles its own sign-in
(single admin password → HS256 session JWT). Bundling a second copy of the UI
into the desktop app would duplicate it and invite version skew with the server.
So the desktop app loads the live panel from the server instead, and stays
useful whether ARTEX runs locally (Docker) or on a remote host.

The native shell earns its keep by doing the things a browser tab cannot:

- a first-class app window, dock/taskbar presence, and (later) tray + global
  shortcuts;
- connection management across local and remote servers;
- OS-keychain credential storage so remote servers can be reconnected without
  re-entering secrets (later phase);
- awareness of the local Docker engine that runs the stack (detect, not
  install);
- (later) driving the local stack lifecycle and signed auto-updates.

## Architecture

```
┌─────────────────────────── ARTEX Desktop (Tauri) ───────────────────────────┐
│  Launcher window ("main")                                                     │
│    static ui/ page  ──invoke──▶  Rust commands (std + serde only)             │
│      • URL + Test/Connect            detect_docker   probe_server             │
│      • Docker status                 load_config     save_config              │
│      • known-servers list                                                     │
│                                                                               │
│  On Connect ──▶ navigate webview to the ARTEX server URL                      │
│                 (panel serves its own UI + login; TLS/JWT as today)           │
└───────────────────────────────────────────────────────────────────────────┘
                     │ http(s)
                     ▼
        ARTEX Go server (local :8787 / dev :18787 / remote host)
```

The Rust side is deliberately dependency-light (standard library + serde) so the
shell is small and easy to audit — fitting for a security tool. Everything that
talks to the ARTEX API is the panel itself, running in the webview.

## Phases

### B1 — thin-client shell *(this milestone; scaffolded in `desktop/`)*

- Launcher: enter a server URL (local or remote), **Test** (TCP reachability
  probe), **Connect** (navigate the window to the panel).
- Docker detection via the CLI (`docker version`): detected / installed-but-
  stopped / not found. Never installs Docker.
- Config persistence: last URL + a short known-servers list in the app config
  dir. No secrets stored.
- Build-free frontend (static `ui/`), so the only toolchain is Rust + Tauri CLI.

### B2 — credentials + isolation

- **OS keychain** (via the `keyring` crate or `tauri-plugin-stronghold`) for
  per-server secrets; optional auto-login by POSTing the stored password to the
  panel's login endpoint and carrying the session.
- **Isolated panel window**: open the panel in a separate window that is granted
  **no** Tauri IPC, so remote panel content can never reach the app's native
  commands. B1 navigates the launcher window itself, which is acceptable for
  local/own servers but should be hardened before routine remote use.
- Multiple concurrent server windows / profiles.

### B3 — stack lifecycle + distribution

- Start/stop/inspect the local Docker Compose stack from the shell (using the
  existing `docker-compose*.yml`), with health surfacing.
- Tray icon, global shortcuts, deep links.
- Signed builds + auto-update for macOS/Windows/Linux; CI build matrix.

## Security notes

- **Remote content + IPC.** The core rule: never expose native commands to a
  remotely loaded page. B1 keeps the command surface tiny and local-only in
  intent; B2 moves the panel into an IPC-less window to enforce it structurally.
- **TLS.** Remote servers should be reached over HTTPS; the probe is plaintext
  TCP only (reachability), while the actual session is whatever the panel
  negotiates. A later phase can warn on non-TLS remote URLs.
- **No secrets in config.** `config.json` holds URLs only; credentials belong in
  the OS keychain (B2).

## Build & environment

Tauri compiles per-OS and needs the platform webview libraries
(<https://tauri.app/start/prerequisites/>). The Linux build needs the
`webkit2gtk-4.1`/`librsvg` dev packages; these are installed on the ARTEX dev
box (Zorin 18 / Ubuntu 24.04), and the scaffold **compiles and links cleanly
there** — verified 2026-12-27 with `cargo check` and `cargo build --release`
(release binary ~4.6 MB, Tauri 2.13.1).

**Build-dir caveat:** the repo sits on an NTFS/fuseblk mount that does not honor
the exec bit, so Cargo cannot run build scripts it writes into `target/` there
(`Permission denied (os error 13)`). Build with the target dir on a native
Linux filesystem: `export CARGO_TARGET_DIR="$HOME/.cache/artex-desktop-target"`.
See [`desktop/README.md`](../desktop/README.md) for exact commands.
