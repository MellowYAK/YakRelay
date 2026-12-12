# Progress — 0.1.0-dev.3 (2026-12-12)
P0 bootstrap: client CLI, separate loopback-only development server, version, public docs, component map. Windows unit tests and both OS builds passed; details in docs/VALIDATION.md. Go toolchain pinned; full G0 dependency inventory/SBOM open.
G1 FRP isolated data-plane proof: NOT_RUN.
G2 managed MCP and real client compatibility: NOT_RUN.
G3 native OAuth, SSE/STDIO, installation, restore, and UI: NOT_RUN.
G4 hosted service: NOT_RUN; NO_GO.
Next: dependency lock and isolated two-tenant FRP admission proof. No existing product or production service migration.

TLS-01 partial: Caddy 2.11.9 static HTTPS holding endpoint with an issued Let's Encrypt certificate, HTTP-to-HTTPS redirect, persistent certificate storage and automatic renewal configuration. External trusted TLS and static 503 checks passed; no reverse proxy or public YakRelay routes. Certificate survived service restart/reload. Future scheduled renewal and host reboot NOT_RUN. EDGE-01 and all full security/acceptance gates remain open.

OPS-02 partial: Linux source install/update/rollback, separate state/config paths and fixture-tested preservation. Linux VPS source installation and systemd lifecycle/crash recovery passed on 2026-12-12. Actual database backup/migration and production installer remain NOT_RUN.

Headless process and CLI lifecycle commands implemented; UI and data-plane connections remain NOT_STARTED. Windows and Linux VPS live headless HTTP checks passed. The VPS uses the existing user unit, a locked non-root account, linger, persistent user journals and loopback-only listening. Health 200 and expected readiness 503; stop/start/restart and recovery after SIGKILL passed. Live GitHub update/rollback/re-update/no-op and automatic recovery from an injected startup failure passed, with unchanged synthetic configuration/state hashes and verified running executable paths. Temporary test files/override removed. Same product version, distinct Git commits; no real database recovery. Host reboot NOT_RUN. No public deployment, active MCP tunnel or parent capability acceptance.
