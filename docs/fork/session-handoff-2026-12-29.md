# Session handoff — 2026-12-29

Use this note to resume after moving the checkout to a Linux filesystem.

- The plan at [platform-build-plan.md](../platform-build-plan.md) now records
  the DeepSeek dev-stack decision, the native-filesystem Cargo target guidance,
  and four proposed capabilities (not yet approved workstreams).
- `desktop/src-tauri/target/` was cleaned. A clean `cargo check` succeeded with
  `CARGO_TARGET_DIR=/tmp/artex-cargo-check`; use a Linux-native target directory
  for future Tauri builds.
- The running `artex-dev` database was checked read-only: all ten agent roles
  point to LLM profile 3, currently named DeepSeek V4-Pro. The profile metadata
  and bindings were checked, not the credential or API connectivity. Verify
  production separately.
- The checkout was on an NTFS/fuseblk mount. Preserve `.git`, uncommitted
  changes, and ignored local config when copying. Check `git status` after the
  copy; do not discard pre-existing changes or untracked docs.

Resume by confirming the new checkout path/filesystem and worktree state, then
continue from the plan’s proposals and existing workstream status.
