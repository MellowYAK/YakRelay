# Two installation targets

## YakRelay Server — public Linux host (planned)

One Linux VPS with a public DNS name and HTTPS, running YakRelay Server, the FRP server, identity provider, database and edge router. Docker Compose is the planned distribution, with private internal listeners and no general network proxy. Do not deploy this bootstrap publicly. The server command only provides loopback development liveness (/healthz) and explicit not-ready (/readyz). It has no registration, relay, authentication or public publishing yet.

## YakRelay Client — computer hosting MCP (Windows/Linux)

Install one client on each machine, choose the server (hosted or self-hosted), enroll the device, and approve each existing local MCP address. The connection is outbound; ordinary MCP servers remain unchanged. No incoming home-router port forwarding should be required. The current CLI supports local origin validation and TCP diagnostics only. No enrollment/tunnel yet.

## Build targets

```sh
go build -o yakrelay-client ./cmd/yakrelay
go build -o yakrelay-server ./cmd/yakrelay-server
```

Development-only source installer and updater: see [Linux server update](LINUX_SERVER_UPDATE.md). Production installers, Docker Compose, public endpoint routing and database migration remain pending. No public deployment before security gates pass.

## Deploying to the existing server

The owner deploys from Windows with `Deploy-Server.cmd` and reverts with `Rollback-Server.cmd`. Both use only OpenSSH and the local Go toolchain. See [deploying and rolling back](DEPLOY_SERVER.md).

`scripts/server-release.sh` runs on the server as root. It reuses the `releases/`, `current` and `previous` layout of `serverctl.sh` and restarts only active services that execute that binary: `yakrelay-dev` (user unit), `yakrelay-management` and `yakrelay-mcp-private`. Release directories are named with 40 hex characters derived from the build ID, so `serverctl.sh status` and `rollback` still work. `serverctl.sh update` refuses to run over such a release.

Units under `deploy/systemd` are templates. Deployment does not install or change units, Caddy, Keycloak or any configuration.

## Checking sign-ins

`Login-Status.cmd` shows, for the last 24 hours, which step each client sign-in reached: password, return to the client, and YakRelay account. It also reports when a network rule in Caddy blocks a user after a correct password. Use `-Hours 72` for a longer period. It is read-only and prints no passwords, tokens or codes. Account names in the third step need server version dev.45 or later.

## Signing everyone out

`Sign-Out-All.cmd` ends every user sign-in in the `yakrelay` realm after one confirmation. Users sign in again with their current password. Clients that are running lose their connections until then. Accounts, passwords, reservations and the access that MCP clients already received are not changed.

## Resetting a password

`Reset-Password.cmd` asks for an account name. Then press Enter to get a random password, shown once in that window, or type one twice at a hidden prompt. It changes only that account in the `yakrelay` realm. The password is not logged or stored on the computer; the previous one stops working. It uses the Keycloak administrator settings that are already on the server.

## Server layout

Observed on 2026-12-23:

| Kind | Location |
|---|---|
| Shared binary for the three services | `/home/yakrelay/.local/share/yakrelay/current/yakrelay-server` |
| Versions | `/home/yakrelay/.local/share/yakrelay/releases/` |
| Configuration and secrets, owner-only files | `/home/yakrelay/.config/yakrelay/`, `/etc/yakrelay-central/` |
| Persistent data | PostgreSQL 16 on loopback; Keycloak 26.8.2 in `/opt/keycloak-26.8.2` |
| Public edge | `/etc/caddy/Caddyfile`; route template in `deploy/caddy` |
| Deployment history | `/var/lib/yakrelay-deploy/history.jsonl`, created by the first deployment |
