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
