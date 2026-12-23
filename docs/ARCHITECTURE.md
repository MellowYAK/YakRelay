# Architecture baseline V3 — public summary

Status: design, not implementation. Implemented: bootstrap client CLI/origin validation and a separate server development liveness process. No live tunnel.

AI client -> HTTPS Caddy -> YakRelay Go core -> FRP private TCP listener -> encrypted WSS -> local adapter -> approved ordinary MCP origin.

- FRP v0.72.0 upstream without fork (candidate reference; digest and compatibility not yet locked). Do not implement a new tunnel.
- Keycloak candidate for OIDC/MFA, PostgreSQL for tenant/device/endpoint/grant state, Caddy for TLS/ACME, React/TypeScript static dashboard. Exact supported patched versions and digests before deployment.
- The admission hook must verify signed credentials before trusting any user, metadata or RunID; bind device and generation to server-assigned private proxy. Require all relevant hooks, disable unused proxy modes, fail closed. Explicit application heartbeats and work-connection auth. Test both malicious registration and stale in-flight connections.
- Per-endpoint TLS identity between router and local adapter; private listeners not reachable publicly. No public payload logs; the server records one usage line per authorized MCP request (account, project, client, method, tool name, sizes, status, duration). TLS termination is not end-to-end encryption.
- No generic network forwarding, remote shell, automatic port discovery or arbitrary target from server. Locally approved loopback origin only for MVP.
- Native OAuth is authoritative for native profiles; verify canonical public resource and issuer, preserve upstream restrictions, never forward credentials to another audience. Managed OAuth only for explicitly selected unauthenticated origin. Unsupported origins fail with diagnosis.
- Standard Streamable HTTP, no protocol mutation, no automatic replay of uncertain requests. SSE and STDIO (Supergateway v4.4.0 candidate) later, no application-specific code. STDIO process launch locally approved, never from remote text.
- Health signals: tunnel, local MCP, public URL independent. DNS outage does not restart a healthy local server.
- Same binaries and configuration schema for hosted and self-hosted. No required hosted service. Cloud invitation-only until isolation/revocation/abuse controls and acceptance pass.

## Gates
G0 exact dependency pins, licenses, SBOM and source inventory.
G1 isolated two-tenant FRP/WSS/OIDC admission, cross-tenant and stale connections, private listeners, revoke.
G2 managed HTTP interoperability with independent servers, supported real AI clients, streaming/cancel, stable address.
G3 native OAuth/SSE/STDIO, two users/three PCs, clean installation, restore, UI, security review.
G4 hosted beta privacy, abuse, quotas, monitoring and actual demand.
All gates remain open. See docs/COMPONENT_REGISTRY.json.

## Source references
- https://github.com/fatedier/frp/tree/v0.72.0
- https://github.com/supercorp-ai/supergateway/tree/v4.4.0
- https://modelcontextprotocol.io/
- https://www.keycloak.org/
- https://caddyserver.com/
- https://www.postgresql.org/
