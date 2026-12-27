# KORTEX Desktop

A thin native desktop shell (Tauri v2) over the existing ARTEX/KORTEX web panel.
The surface is branded **KORTEX** (product name, window, launcher UI); the crate,
the `com.artex.desktop` identifier, and the embedded engine stay ARTEX. It does
**not** reimplement the panel: a small launcher collects a server URL (local or
remote, defaulting to the dev port `:18787`), reports whether Docker is present,
then points the webview at the server, which serves its own UI and sign-in. The
launcher also includes a **live-command monitor** that streams planner/worker
activity (read-only; the login token stays in webview memory, never on disk).

This is milestone **M7 / B1** of the [platform build plan](../docs/platform-build-plan.md).
See [docs/desktop-tauri.md](../docs/desktop-tauri.md) for the full spec and the
phased plan (keychain, isolated panel window, auto-update are later phases).

## Layout

```
desktop/
  ui/                 static launcher page (no build step — plain HTML/CSS/JS)
  src-tauri/
    Cargo.toml        Rust crate (std + serde only; no heavy deps)
    tauri.conf.json   Tauri v2 config (frontendDist = ../ui, no bundler)
    capabilities/     window capability (core:default only)
    src/
      main.rs         binary entry
      lib.rs          Tauri builder + command registration
      commands.rs     detect_docker, probe_server, load_config, save_config
    icons/            app icons
```

## Build prerequisites

Tauri needs a Rust toolchain and the platform webview libraries. Install the
OS prerequisites once per machine: <https://tauri.app/start/prerequisites/>.

- **Linux** also needs `webkit2gtk-4.1` + `librsvg` dev packages (e.g. on
  Debian/Ubuntu: `libwebkit2gtk-4.1-dev librsvg2-dev build-essential curl wget
  file libxdo-dev libssl-dev libayatana-appindicator3-dev`). These are installed
  on the ARTEX dev box and the scaffold compiles and links there.
  - **NTFS/fuseblk caveat:** if the repo lives on a mount that doesn't honor the
    exec bit (the ARTEX dev checkout is on one), Cargo build scripts fail with
    `Permission denied (os error 13)`. Point the build output at a native Linux
    fs: `export CARGO_TARGET_DIR="$HOME/.cache/artex-desktop-target"`.
- **Windows**: WebView2 (preinstalled on Windows 11) + MSVC build tools.
- **macOS**: Xcode command-line tools.

Then install the Tauri CLI (choose one):

```bash
cargo install tauri-cli --version '^2'    # provides `cargo tauri …`
```

## Run / build

From `desktop/`:

```bash
cargo tauri dev      # run the launcher in a dev window
cargo tauri build    # produce a native installer/bundle for the current OS
```

There is no Node/npm step: the frontend is the static `ui/` folder, served
directly by Tauri.

## What B1 does

- **Connect to local or remote ARTEX.** Enter a URL (default
  `http://127.0.0.1:18787` for the dev stack; a default install listens on `:8787`). "Test" does a TCP
  reachability probe; "Connect" navigates the window to the panel and remembers
  the server.
- **Docker awareness.** Reports detected / installed-but-stopped / not-found.
  It never installs Docker.
- **Remembers servers.** The last URL and a short MRU list are stored in the
  app config dir (no secrets).

## Not yet (later phases)

- OS-keychain storage of per-server credentials and auto-login.
- An **isolated** panel window with no Tauri IPC exposed to remote content
  (B1 navigates the launcher window itself; fine for your own/local servers).
- Managing the local Docker stack lifecycle (start/stop) from the shell.
- Signed auto-updates.
