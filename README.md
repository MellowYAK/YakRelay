# YakRelay — Universal MCP Publisher

**Status: 0.1.0-dev.4 — development bootstrap. Not a working public relay yet.**

YakRelay is an independent open-source publisher for ordinary MCP servers. Run your existing application, point one YakRelay client at its local MCP endpoint, and (once the relay is implemented) receive a stable HTTPS URL. No application-specific connector, embedded YakRelay SDK or changes to the MCP server's source code should be required. Standard public URL/auth configuration may still be needed.

## Product goal
- One Windows/Linux client, multiple computers and MCP endpoints per account.
- Cloud and self-hosted deployments use the same code; self-hosting does not require our cloud.
- Stable endpoint identity independent of home IP, with outbound encrypted tunnels behind NAT/CGNAT.
- Standard Streamable HTTP first; legacy SSE and STDIO via generic adapters in later milestones.
- Preserve native MCP authentication or use an explicit managed authentication profile. Never expose unauthenticated local tools.
- Local approval of each service, tenant isolation, revocation, no general-purpose remote computer access.

## Two installable components (planned release)

**YakRelay Server:** Linux VPS / self-hosted server or hosted cloud. **YakRelay Client:** Windows or Linux computer running ordinary MCP servers. The client initiates outbound encrypted connections to the server; no home router port forwarding. One client publishes multiple approved services.

See [deployment roles](docs/DEPLOYMENT.md).

## What exists today
A Go client CLI, a strict local origin validator, and a separate loopback-only development server with liveness and not-ready endpoints. This release does not start a relay, connect an AI client, publish a port, implement OAuth, or deploy a cloud service. Docker, FRP, identity, and database integration are pending.

## Linux server (development only)

[Install, update from GitHub and rollback without changing persistent settings](docs/LINUX_SERVER_UPDATE.md). The development server remains loopback-only; production relay is not ready.

## Development
Use a supported Go toolchain; see docs/DEVELOPMENT.md. No third-party Go dependencies in this milestone.

```sh
go test ./...
go run ./cmd/yakrelay version
go run ./cmd/yakrelay-server version
go run ./cmd/yakrelay validate-url http://127.0.0.1:8000/mcp
go run ./cmd/yakrelay doctor http://127.0.0.1:8000/mcp
```

The doctor checks only TCP reachability on the explicitly provided loopback target; it does not verify MCP protocol compatibility, authentication, tunnel, or public reachability. The validator accepts literal loopback addresses and localhost (canonicalized to 127.0.0.1). It requires an explicit port and rejects credentials, queries, fragments, and nonlocal targets in this initial profile.

## Project records
- [Architecture and acceptance gates](docs/ARCHITECTURE.md)
- [Development rules](docs/DEVELOPMENT.md)
- [Validation evidence](docs/VALIDATION.md)
- [Two installation targets](docs/DEPLOYMENT.md)
- [Component registry](docs/COMPONENT_REGISTRY.json)
- [Version history](CHANGELOG.md)
- [Current progress](PROGRESS.md)
- [Security policy](SECURITY.md)

License: Apache-2.0 (see LICENSE).


## Headless server
One server binary. Default is headless; use yakrelay-server start --headless. The planned web UI is not implemented, and --web-ui explicitly refuses. Service lifecycle, logs, health and configuration summary are available via scripts/serverctl.sh. Connections and writable application settings are not implemented.


## Private MCP pilot
See [YakIndex pilot](docs/PILOT_YAKINDEX.md) and [central account/local client contract](docs/CLIENT_SERVER_CONTRACT.md). Manual registry, TLS-pinned local adapter and bearer-checked loopback edge are implemented. Real YakIndex loopback MCP test passed; FRP/WSS, public ingress and central login are not ready.
