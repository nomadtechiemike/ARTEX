# ARTEX docs index

One line per document, grouped by subsystem, so a question starts at the right
doc instead of a blind grep or a trial run. Start here. The code-level map is
[ARCHITECTURE.md](ARCHITECTURE.md); the program/roadmap is
[platform-build-plan.md](platform-build-plan.md); the fork's running journal is
[fork/worklog.md](fork/worklog.md).

## Orientation
- [ARCHITECTURE.md](ARCHITECTURE.md) — code-level architecture companion to the README.
- [platform-build-plan.md](platform-build-plan.md) — the program: workstreams, harvested-borrows table, milestones, status.
- [combined-security-platform-review.md](combined-security-platform-review.md) — Decepticon + ARTEX architecture review (untracked; do not commit).

## Agents, LLM & models
- [claude-oauth.md](claude-oauth.md) — running the planner/workers/chat on a **Claude subscription** (`claude-oauth`); consumer cyber-safeguard refuses offensive turns.
- [claude-oauth-design.zh.md](claude-oauth-design.zh.md) / [claude-oauth-impl-notes.zh.md](claude-oauth-impl-notes.zh.md) — (Chinese) the `claude-oauth` format design + implementation notes.
- [local-models.md](local-models.md) — running ARTEX on a self-hosted/local model; proof-gated goal closure on a weaker model.
- [maas-cache-affinity.md](maas-cache-affinity.md) — provider endpoint cache-routing / affinity.
- [llm-data-retention.md](llm-data-retention.md) — where/how model-call records are stored.
- [context-telemetry.md](context-telemetry.md) — per-call LLM context-size telemetry.

## Verification & evidence
- [independent-verifier.md](independent-verifier.md) — **WS5** independent-verifier spec (V1–V4; a finding isn't proven by its own finder).
- [clean-room-retest.md](clean-room-retest.md) — clean-room re-verification (`ARTEX_CLEAN_ROOM_RETEST`); holds high/critical until an independent retest reproduces.
- [vulnerability-traffic-evidence.md](vulnerability-traffic-evidence.md) — multi-traffic evidence binding on a finding.
- [identity-diff.md](identity-diff.md) — `diff_identity`: compare two recorded exchanges for authorization testing.
- [operator-advisory-review.md](operator-advisory-review.md) — reviewing a cited CVE/GHSA advisory.

## Specialist profiles & attack methodology
- [specialist-worker-profiles.md](specialist-worker-profiles.md) — **WS1** per-intent `profile` design (partly implemented).
- [external-surface-methodology.md](external-surface-methodology.md) — black-box external attack-surface field lessons.
- [rsi-lessons.md](rsi-lessons.md) — RSI lessons extracted from closed tasks (shadow mode).
- [login-guard.md](login-guard.md) — avoiding account lockout during auth testing.
- [injection-probes.md](injection-probes.md) — the four in-code injection-probe tools (bounded request sets).
- [scanner-user-agent.md](scanner-user-agent.md) — opt-in stable ARTEX User-Agent.
- [ctf-mode.md](ctf-mode.md) — `task_mode: ctf` for owned lab/CTF targets.
- [android.md](android.md) — the `android_apk` coverage profile (APK targets).
- [ghidra.md](ghidra.md) — static native-binary analysis via a Ghidra sidecar.

## Execution sandbox & runtime
- [SANDBOX.md](SANDBOX.md) — sandbox overlay (`docker-compose.sandbox.yml`): panel vs worker split.
- [sandbox-runtime-evaluation.md](sandbox-runtime-evaluation.md) — runtime-backend decision + historical research.
- [bubblewrap-backend-plan.md](bubblewrap-backend-plan.md) — superseded: Docker is the execution backend.
- [LANDLOCK.md](LANDLOCK.md) — worker filesystem policy (Landlock).
- [managed-execution-scope-and-audit.md](managed-execution-scope-and-audit.md) — execution scope + access audit (partially implemented).
- [runtime-script-targets.md](runtime-script-targets.md) — script target extraction under required Docker mode.
- [MCP-CONTAINERS.md](MCP-CONTAINERS.md) — task-scoped stdio MCP in a per-task container.
- [network-access.md](network-access.md) — explicit `network_access` requests.

## Traffic capture & proxy
- [traffic-har.md](traffic-har.md) — HAR 1.2 import/export.
- [traffic-rewrite-rules.md](traffic-rewrite-rules.md) — capture-proxy rewrite rules.
- [traffic-socks5.md](traffic-socks5.md) / [traffic-socks5-udp.md](traffic-socks5-udp.md) — opt-in SOCKS5 inbound (TCP / UDP ASSOCIATE) raw recording.
- [traffic-transparent.md](traffic-transparent.md) — opt-in Linux transparent TCP inbound recording.
- [traffic-tamper-hooks.md](traffic-tamper-hooks.md) — operator-only constrained Go tampering hooks.
- [browser-navigation.md](browser-navigation.md) — panel page-navigation model.

## Background cognition
- [dreamer-proposal.md](dreamer-proposal.md) / [dreamer-background.md](dreamer-background.md) / [dreamer-settings.md](dreamer-settings.md) — Dreamer background memory consolidation (off by default).
- [jepa.md](jepa.md) — optional `artex-jepa` world-model sidecar.

## Integrations & interfaces
- [MCP_SERVER.md](MCP_SERVER.md) — `artex-mcp-server`: expose a running ARTEX over MCP.
- [chat-bridge.md](chat-bridge.md) — inbound chat bot (e.g. Telegram).
- [desktop-tauri.md](desktop-tauri.md) — **WS6** KORTEX desktop (Tauri; M7/B1 shipped).
- [ai-pr-review-technology.md](ai-pr-review-technology.md) — AI PR-review integration plan (research/design).

## Ops, deployment & testing
- [OPS.md](OPS.md) — operations (Docker-first).
- [local-systemd-deployment.md](local-systemd-deployment.md) — systemd deployment.
- [task-archive-storage.md](task-archive-storage.md) — task archive storage (local / S3).
- [vedas-catalog.md](vedas-catalog.md) — local VEDAS signature catalog CLI.
- [install-video-script.md](install-video-script.md) — installation walkthrough script.
- [XBOW_BENCHMARK.md](XBOW_BENCHMARK.md) — XBOW benchmark harness.
- [go-test-isolation.md](go-test-isolation.md) — repeating the Go transport/cooldown tests.

## Fork-specific (`docs/fork/`)
- [fork/worklog.md](fork/worklog.md) — running journal of decisions/findings on this fork (start here for "what did we decide/observe").
- [fork/README.md](fork/README.md) / [fork/install.md](fork/install.md) / [fork/configuration.md](fork/configuration.md) / [fork/runbook.md](fork/runbook.md) — fork setup, LLM profiles, run procedures.
- [fork/ws5-verifier-proof.md](fork/ws5-verifier-proof.md) + `.sql` — WS5 verifier live-proof recipe (seed + procedure).
