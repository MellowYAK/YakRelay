# Changelog

## 0.1.0-dev.3 - 2026-12-12
- Explicit headless start, default headless, legacy serve-dev alias retained.
- Development systemd unit uses headless; add CLI service lifecycle, logs, health and configuration summary.
- Unsupported web UI and connection registry report unavailable rather than fabricated state.
- Local Windows live headless health and readiness tested; Linux cross-build passed. No VPS deployment or relay readiness.
- Subsequent Linux VPS validation: verified Go archive, non-root source install, existing headless user service, lifecycle/crash recovery, private persistent journal, loopback health 200/readiness 503 and rejected public listener/UI. No relay readiness; see docs/VALIDATION.md. Deployment documentation expanded; application version unchanged.
- Live GitHub commit update, rollback, re-update and no-op restart passed with unchanged synthetic config/state hashes. A temporary systemd startup failure confirmed automatic restoration of the previous release; test override removed. These are same-version development commits, not real database recovery.
- Configure the planned Caddy edge for a static HTTPS 503 response with a verified Let's Encrypt certificate, automatic renewal configuration, HTTP redirect and restricted non-root service. Add reusable examples and verified dependency metadata. YakRelay stays loopback-only; no application routes or MCP proxy are exposed.

## 0.1.0-dev.2 - 2026-12-12
- Add non-root Linux install/update/status/rollback from a clean Git commit snapshot, isolated versioned releases and atomic current pointer.
- Preserve persistent config and state outside releases; failed builds keep the active release unchanged.
- Add optional development systemd user service and liveness-checked restart path; actual systemd acceptance pending.
- Linux fixture verified update/rollback and unchanged dummy config/data hashes; real account database and public relay remain unimplemented.
- Graceful SIGTERM support for Linux server.

## 0.1.0-dev.1 — 2026-12-12
- Initialize the independent YakRelay source repository from the existing GitHub main branch.
- Establish product contract, component registry, engineering gates, development and security policies.
- Add versioned CLI, local HTTP(S) origin validation, and explicit loopback TCP diagnostics.
- Add independent server entry point and loopback-only health endpoints (not-ready until relay exists).
- Add unit tests for permitted and rejected origins, CLI diagnostics, shared version and server health.
- No FRP tunnel, external endpoint, OAuth, dashboard, installer or public deployment implemented.

All future entries must distinguish implementation, actual verification and release/acceptance. Do not label a feature working solely because code exists.
