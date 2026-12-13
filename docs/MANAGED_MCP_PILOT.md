# First managed MCP pilot — dev.8

**Private acceptance only.** The central account API and Keycloak deployment from dev.7 are preserved. This is a manually approved single-device / single-route gateway, not the finished multi-device provisioning system. Public MCP readiness is NOT verified. Do not replace the existing private dev.4 registry, expose a write-capable origin, disable OAuth, or publish the FRP backend.

## 1. Existing installation

Read VALIDATION.md, CENTRAL_MANAGEMENT.md and the exact deployed configuration privately. Use the existing git updater. Keep the PostgreSQL database and Keycloak realm, users, secret files, Caddy certificates, 2 GiB swap and existing pilot intact. Back up the relevant configurations and database before changing them. Measure the small VPS during acceptance.

Build the dev.8 Windows client binary using scripts/build-client-windows.ps1. Preserve the currently signed-in desktop process until coordinated upgrade; its session is memory-only. The new CLI can run a separate managed adapter. No need to stop existing independent MCP server services.

## 2. Approve the exact read-only target

The existing dedicated independent MCP server read instance is 127.0.0.1:8767/mcp. Verify actual role, root, token and port, not merely TCP liveness. The user's screenshot shows a central reservation at 8766 (existing write instance). Do not expose that instance. Confirm the intended read-only pilot and actual EXAMPLE USER OIDC subject privately, then use explicit compare-and-set on the existing central reservation:

```bash
BIN="$HOME/.local/share/yakrelay/current/yakrelay-server"
CFG="$HOME/.config/yakrelay/management.json"
"$BIN" manage rebind "$CFG" "<actual EXAMPLE USER subject>" examplemcp \
  http://127.0.0.1:8766/mcp http://127.0.0.1:8767/mcp
```

The command checks the existing value and preserves owner, slug and public URL. If it conflicts, inspect before changing anything. A fresh reservation can instead be made in the existing client at the approved read-only URL. Do not delete the old registry or broaden local permissions.

## 3. Distinct credentials and local managed adapter

Create separate high-entropy random credentials: native MCP bearer (already held locally for the read instance), bridge token, per-device proof, FRP transport token. Never reuse these or print them in chat, logs, shell arguments or Git. The bridge token is known to the edge and stored in its private file; only its SHA-256 digest is needed by the adapter. The native token never leaves the client machine. Transfer necessary credentials through an authorized private channel. Restrict Windows ACLs and Linux files/directories to the service owner; do not put generated secrets in the repository.

Use a fresh adapter certificate/key directory and unused private adapter/relay ports. Example commands:

```text
yakrelay pilot cert <new-private-directory>
yakrelay pilot managed-adapter 127.0.0.1:18001 http://127.0.0.1:8767/mcp <bridge-digest-file> <adapter.crt> <adapter.key> <native-token-file>
```

The adapter injects the locally stored native credential only for a valid distinct bridge bearer and the exact approved MCP path. It rejects arbitrary origins, methods, headers and redirects. Do not stop the existing dev.4 adapter or use its certificate for a different target. Use the new certificate's actual SHA-256 leaf pin.

Initialize a **separate** protected managed registry with EXAMPLE USER, then add the one approved route using the existing pilot init/add CLI. Supply bridge digest and adapter leaf pin as two lines on stdin. The registry still uses the pilot schema, but the token_sha256 field now represents the bridge credential, not the native bearer. Choose an unused relay port 20000–29999; sample 20002. Keep the existing dev.4 registry intact. The device identifier must match the approved client and admission config.

## 4. Private FRP admission

Official locked FRP v0.72.0 only. Keep all FRP and admission backend listeners on loopback. Example admission.json (illustrative port/device only, digest placeholder must be replaced):

```json
{
  "device": "desktop-example",
  "device_sha256": "<SHA256 of dedicated device proof>",
  "proxy_name": "alice-examplemcp-20002",
  "port": 20002
}
```

```bash
"$BIN" admission-serve <private-admission.json> 127.0.0.1:18781
"$BIN" pilot managed-frp-config <managed-registry.json> <absolute-frp-token-file> 18777 127.0.0.1:18781 > <private-frps.json>
frps verify -c <private-frps.json>
```

Generate the client config using existing approved-client JSON schema (see internal/pilot/frp.go) with exactly one proxy, actual adapter and relay ports, verified hostname and FRP token file. Then:

```text
yakrelay pilot managed-frp-config <approved-client.json> <device-id> <private-device-proof-file> <new-private-frpc.json>
frpc verify -c <new-private-frpc.json>
```

The generated client file contains the device proof; do not print it. The server hook checks a separate device proof on Login, assigns a fresh RunID, strips the proof from retained metadata, and restricts proxy type/name/port and subsequent operations. Explicit heartbeat/lease. Native FRP token auth is also required. This static one-device gate is not production enrollment/revocation; stop/restart the isolated instance and rotate credentials to revoke. Never expose the hook, private ports, dashboard or arbitrary FRP paths. The pinned upstream WSS path is /~!frp; TLS must terminate at Caddy before the loopback FRP WebSocket backend (previous isolated proof verified this architecture). Use the existing trusted CA/hostname checks. Do not connect directly to the FRP TLS listener using WSS; prior test failed. Do not bypass the previous Windows frpc execution restriction. Resolve legitimate local policy separately with the operator or report the blocker.

Run an isolated Linux end-to-end WSS proof **with this actual hook**, before any WAN publication. Verify successful authorized route, wrong proof, wrong native FRP token, unauthorized name/port/type, stale RunID, hook unavailable, reconnect, certificate mismatch and pin failure. Keep diagnostic logs without secrets. The previous dev.7 WSS proof did not include this hook.

## 5. OAuth for MCP, separate from desktop sign-in

Use the existing Keycloak realm/issuer and a **dedicated predefined OAuth client for this single MCP resource**, with authorization code + mandatory S256 PKCE, exact real ChatGPT redirect URI from its configuration page, no direct password grants, no wildcard redirect, no anonymous dynamic registration. The actual client identifier is passed as oauth_client in the gateway config. Configure scope yakrelay.mcp.read and audience **https://relay.example.com/alice/examplemcp/mcp**, and confirm active introspection from the existing confidential management client reports exact issuer, subject, azp=the dedicated client, correct resource audience, scope, exp and typ=Bearer. Check nbf. Verify the resource parameter is handled correctly at authorization/token issuance (including wrong resource denial); do not assume a static audience mapper alone proves MCP OAuth compliance. Do not accept desktop management access tokens or arbitrary realm tokens. Do not implement a second password engine. If existing Keycloak cannot satisfy the verified resource binding, stop and document the precise blocker.

Example private mcp-edge.json (paths only):

```json
{
  "management_config": "/home/yakrelay/.config/yakrelay/management.json",
  "registry": "/home/yakrelay/.config/yakrelay/managed-pilot.json",
  "bridge_token_file": "/home/yakrelay/.config/yakrelay/managed-bridge-token",
  "listen": "127.0.0.1:18782",
  "oauth_client": "yakrelay-examplemcp-mcp"
}
```

```bash
"$BIN" mcp-serve <private-mcp-edge.json>
```

The private gateway serves RFC 9728 metadata at /.well-known/oauth-protected-resource/alice/examplemcp/mcp and (single-route compatibility only) /.well-known/oauth-protected-resource. Unauthenticated MCP requests receive 401 and a resource_metadata challenge. Every request must pass dedicated MCP token introspection, central account ownership and exact reservation-origin match. The OAuth token is not forwarded to the adapter; the edge uses the distinct bridge credential after verifying the pinned TLS leaf. The local adapter injects the native bearer. Current proxy limits are 128 KiB request, 30s response header, 2min total per request. This is not full production MCP transport support.

References: official [OpenAI plugin authentication](https://developers.openai.com/plugins/build/auth), [FRP server plugin](https://gofrp.org/en/docs/features/common/server-plugin/), [FRP v0.72.0 source](https://github.com/fatedier/frp/tree/v0.72.0).

## 6. Acceptance and exposure boundary

First test loopback: metadata and 401, actual OIDC code exchange with resource and scope, wrong issuer/audience/client/scope/expired and different user rejected, mismatched reservation denied, wrong bridge and adapter certificate denied, MCP initialize/list_tools/read tool via real read-only independent MCP server. Then test private FRP/WSS with all admission hooks and the actual Windows device only if its legitimate execution policy permits. Test loss of WAN/reconnect and repeat calls. Do not claim real MCP until a real MCP SDK round trip passes through all layers.

After these checks, review Caddy's existing source allowlist. ChatGPT discovery/token requests originate externally, not from the operator IP. Configure only exact required OAuth discovery/authorization/token, MCP metadata and approved route, with secure TLS, bounded ingress, rate limits and no admin exposure. Verify source restrictions do not block the chosen OAuth client. Do not replace current Caddy configuration blindly. Use an isolated authorized deployment and rollback on failure. Public FRP must never expose the raw backend, and must have the verified device hook. Test from an independent external client and finally the actual ChatGPT plugin with OAuth, using the registered client details in advanced settings if required. No public release if any security/transport gate is unresolved.

Current desktop status remains pending_transport by design; it does not observe the new private gateway or claim a live endpoint. Automatic enrollment, multiple active projects, durable refresh sessions, centralized revocation and accurate live status remain future work. Update README/CHANGELOG/PROGRESS/VALIDATION/registry with actual evidence only.


Dev.12 compatibility: see PROJECT_MANAGEMENT.md. Run additive management migration before restarting API. The mcp-serve config now requires approved_revision (actual generation of an independently approved reservation). Stop older gateways before enabling edits. Do not treat a new reservation generation as automatic approval. Existing private OpenSSH proof is documented in VALIDATION.md.

Dev.15 Keycloak resource-indicators: resource_secret_file optionally selects a private resource-client secret for mcp-serve. Its introspection client ID is derived from the exact public MCP URL; the resource client must have that exact client ID and resource_url attribute. Never disable Keycloak's introspection audience checks. The dedicated ChatGPT RP remains oauth_client with mandatory PKCE and exact callback. Management's existing client/secret remain unchanged.

For a write-capable origin, private mcp-serve config requires required_scope yakrelay.mcp.write and an issued token with that exact scope. Do not label write access as yakrelay.mcp.read.

Dev.22 compatibility: ChatGPT sends MCP 2026-07-28 `server/discover`, while the approved independent MCP server 8766 origin speaks the older `initialize` protocol. The existing authenticated gateway now translates the 2026 tool subset (`server/discover`, `tools/list`, `tools/call`) through short-lived native sessions on the same pinned adapter. It does not translate resources, prompts, subscriptions or long-running input requests. The compatibility path keeps OAuth owner/reservation/scope checks, bridge credentials and native bearer separation. Do not describe full MCP 2026 support or active ChatGPT tool access until real acceptance passes. See the [official versioning and compatibility rules](https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/docs/specification/2026-07-28/basic/versioning.mdx).
