# Validation — 2026-12-12, 0.1.0-dev.1
Actual Windows amd64 execution: Go 1.26.12 archive SHA-256 verified, gofmt and go vet exit 0, go test -count=1 ./... exit 0 in four packages (client, server, origin, buildinfo). Windows client and development server version commands returned 0.1.0-dev.1. Local origin and CLI unit tests passed. HTTP handler tests cover healthz 200, readyz 503 and absent MCP route 404; loopback listener validation passed. Linux amd64 cross-builds succeeded; Linux runtime NOT_RUN.
Local untracked build SHA-256:
- Windows client: 72d4969bb5a6007d3492f2de3de94683d398bf88785fd6b6925a81ccc1738228
- Windows dev server: 737713c5c8132f3485480547d17a6d2ce494ccfeae98b46decb923509b4a4eb99
- Linux server: 63c183da7ae8da58153b50f1a14ccd94c5e6ce51607b23691a126e7cf6453005
- Linux client: 05787cf9e9fee560b3330bb04e08495c1efb35a519858b9ce45e7ddbfd6e4099

NOT_RUN: FRP/WSS tunnel, identity enrollment, OAuth, real MCP calls, revocation, tenant isolation, streaming, live Linux, installers and public deployment. Docker engine was unavailable and not started. All product acceptance gates remain OPEN.


## 0.1.0-dev.2 update fixture - 2026-12-12
Linux amd64 isolated non-root test using local Git upstream, two Go fixture versions and one deliberately broken commit. Install, update, repeat/no-op, rejection of broken build, rollback and identical SHA256 of dummy administrator and user state files passed. Tested script SHA256 14ee5dd0dfbc537767515a3a229286772a7ef4b3197c969f56087f20be99f65b. Local Windows copy hash matched. Reproduction: bash tests/server-update-fixture.sh (non-root Linux). Systemd restart, real user database/migrations and production deployment NOT_RUN.


## 0.1.0-dev.3 (2026-12-12)
Go fmt/vet/test passed on Windows (four packages); Windows and Linux amd64 builds succeeded. Bash syntax check passed. Actual local Windows server process on temporary loopback port returned health: version=0.1.0-dev.3, ui_mode=headless, relay_ready=false, connections_supported=false; readiness HTTP 503. Web UI invocation rejected with exit 2. Test process stopped. Linux systemd commands, updated updater fixture, remote install and real tunnel NOT_RUN.

## Linux VPS headless acceptance — 2026-12-12, 0.1.0-dev.3

This subsequent evidence supersedes the Linux install/systemd NOT_RUN entries above, within the development bootstrap scope only. Initial installed GitHub main commit: `559223f7e1a8889a52e5023f74b6ad35f98e2e83`. Environment: Ubuntu 24.04.5 LTS, Linux amd64, one vCPU and approximately 1 GiB RAM. No previous YakRelay installation or conflicting listener was found. Existing services and security settings were preserved.

- Go 1.26.12 Linux amd64 archive SHA-256 matched official HTTPS download metadata: `625e6b3f7170876645a980a9c5813c1bba8b3182ba2d06f002b8dcbb599b9f1f`. Installed toolchain reports `go1.26.12 linux/amd64`; see `build/locks/go-linux-amd64.json`.
- Official private GitHub checkout cloned using a repository-scoped read-only deploy key outside source control, strict GitHub SSH host key checking and an exact repository URL transport rewrite. No account-wide GitHub token copied to the VPS. Host SSH key matched domain/IP observations and the authenticated host's key; initial trust was first-use, without an independent out-of-band fingerprint.
- `scripts/serverctl.sh install` ran as locked nologin account `yakrelay`, UID 1000, without sudo, adm or systemd-journal membership. Go formatting, vet and uncached package tests passed on Linux and Windows; Linux Bash syntax check passed. All four project Go packages passed.
- Unmodified `deploy/systemd/yakrelay-dev.service` installed as the dedicated user's unit. Enabled, active/running, `start --headless`, `Restart=on-failure`, three-second delay, `NoNewPrivileges=yes`, `UMask=0077`. Linger enabled and user manager running; actual host reboot NOT_RUN.
- `/healthz` HTTP 200; `/readyz` expected HTTP 503; `/mcp` HTTP 404. JSON reports version 0.1.0-dev.3, headless, relay_ready=false, connections_supported=false. `ss` showed only `127.0.0.1:18776` for YakRelay; external TCP probes to 18776/18777 were refused.
- CLI start, stop, restart, status, health, config and logs passed. Stop removed liveness; start restored it; restart changed the PID. Forced SIGKILL changed PID 12358 to 12368 after the configured delay, with systemd restart count 1. User CLI logs contained the actual start and recovery records in persistent journald storage.
- Connections explicitly unavailable with exit 3. Web UI and nonloopback listener starts rejected with exit 2. Config is a fixed development summary, not writable application settings.
- Existing isolated Linux fixture passed install, update, no-op, deliberately broken-build refusal, rollback and unchanged synthetic configuration/state hashes. This fixture is not the deployed systemd service or a real application database.
- Live commit update/rollback remains pending at this evidence checkpoint. Synthetic preservation probes have been placed in the deployed configuration/state directories for that test; no real administrator/user/MCP database exists.

Paths: source `/home/yakrelay/YakRelay`; release store `/home/yakrelay/.local/share/yakrelay/releases/COMMIT`, atomic `current`/`previous`; configuration `/home/yakrelay/.config/yakrelay`; state `/home/yakrelay/.local/state/yakrelay`; user unit `/home/yakrelay/.config/systemd/user/yakrelay-dev.service`; logs in the user's persistent journal under `/var/log/journal`.

No application code changed for deployment, so version remains 0.1.0-dev.3. Public relay, FRP, identities, authentication, authorization, real database migrations/restore, GUI and all full V3 acceptance gates remain unimplemented or unaccepted. Binary rollback must remain separate from future database recovery.
