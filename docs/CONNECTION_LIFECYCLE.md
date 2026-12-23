# Connection lifecycle — dev.13

This is a functional, single operator-provisioned private OpenSSH pilot, not automatic device enrollment or public MCP OAuth acceptance.

## Dashboard

Connect starts an owned Windows OpenSSH process and an exact-target TLS adapter only after the central API confirms the current reservation's approved revision, origin, bridge digest, certificate pin, device SSH account and assigned remote loopback port. Disconnect stops only the processes this client owns. Reconnect stops and starts that same approved binding. The automatic-reconnect checkbox enables up to three consecutive attempts with increasing delay, and periodic server authorization checks (20 seconds). Login expiry, sign-out, binding revocation and closing the client stop owned connections. Sessions remain memory-only; no refresh or unattended login. Editing or deleting a reservation first stops its owned connection. External independent MCP server, manually started adapters and SSH processes are not adopted or stopped. A normal SSH console may be visible; hidden SSH is not accepted yet.

Refresh reads the server's actual pinned TLS probe result (only for the matching approved route). Test connection checks local TCP reachability, an authenticated server-side MCP initialize through the private TLS adapter, and the public URL's unauthenticated HTTP/OAuth challenge. It never invokes an MCP tool. A TLS or private MCP pass does not mean the public endpoint works. Copy URL copies the reserved URL; View logs displays bounded, sanitized lifecycle events from this session. Legacy API state pending_transport remains for older clients; new UI uses the connection field.

## Server deployment

Back up the existing private configuration/database, update via the existing serverctl mechanism, verify exact version and restart the separate management service. No new DB schema change is required after dev.12. Existing Caddy management subpath /api/v1/projects/* must allow the authenticated GET and POST /api/v1/projects/{slug}/connection routes, retaining existing source restrictions and bounds.

The existing management.json accepts four optional fields (all or none):

```json
{
  "connection_registry": "/home/yakrelay/.config/yakrelay/approved-ssh-pilot.json",
  "connection_revision": "<actual approved reservation revision>",
  "connection_ssh_account": "yakrelay-device-desktop",
  "connection_bridge_file": "/home/yakrelay/.config/yakrelay/approved-bridge-token"
}
```

Use the actual existing operator-approved one-route registry, distinct bridge credential and SSH account/remote port previously verified. Paths above are examples, not instructions to overwrite any existing files. Validate the exact native read-only origin, certificate pin, bridge digest, central subject, revision and SSH restrictions. Never copy a revision into the approval just because it exists. For EXAMPLE USER, central independent MCP server currently points to 8766; existing read-only pilot is 8767. Do not silently expose 8766 or rebind the existing project; get the operator's explicit approval for a matching target, or use a separate approved test reservation. Do not broaden public routes. If approval is absent or mismatched, status is explicit and Connect does not start a tunnel.

## Local device preparation

After explicit operator approval, create a dedicated directory under:

%LOCALAPPDATA%/YakRelayClient/connections/<relay hostname>/<account slug>/<project slug>/

Restrict the directory and every file to the current user and SYSTEM. Do not use a symlink/reparse directory. No private credentials in Git or logs. Required files:
- connection.json (see below)
- device (dedicated SSH private key), known_hosts (administrator-verified host key)
- adapter.crt, adapter.key (matching approved certificate)
- native.token (approved local origin bearer; never transferred to server)
- bridge.sha256 (digest matching approved distinct bridge credential)

```json
{
  "base":"https://relay.example.com",
  "account":"alice",
  "project":"examplemcp",
  "revision":"<actual approved reservation revision>",
  "local_url":"http://127.0.0.1:8767/mcp",
  "adapter_port":18012
}
```

The values must match the actual current approved binding. Choose an unused local loopback port. The existing 18011 adapter and manual SSH process are not adopted. Confirm the exact remote loopback port is free before Connect; do not stop unrelated processes. Use the actual dedicated server account restricted to its assigned port, no shell. The official signed system OpenSSH client and existing strict SSH config/ACL validation are used. Do not disable Defender or change any security policy.

## Acceptance

Run go vet ./... and go test -count=1 ./.... Tests exercise authenticated owner-only status and initialize against a real TLS fixture, wrong pin and revision denial, UI action dispatch with a simulated owned runner, bounded retry/expiry and actual Windows kill-on-close Job Object for an owned harmless child. These are not live SSH acceptance.

On the deployed server and enrolled Windows device, sign in, Connect, refresh, Test connection, Disconnect and verify remote listener disappears, Reconnect, interrupt the approved owned connection and verify actual retry, sign out and verify shutdown. Confirm unrelated origins and processes remain untouched. Record actual evidence, including native MCP initialize/tools/list/read-only call through the authorized pilot. Test exact OAuth/resource binding separately before any public MCP publication. Device enrollment automation, multiple concurrent live routes, persistent refresh login, full public OAuth/ChatGPT and Windows clean-machine acceptance remain open.

Dev.14 runtime preflight uses YakRelayTransportCheck.exe for native private ACL checks and the installed built-in Authenticode command API (embedded/catalog signature), followed by direct ssh -G option verification. It does not execute a PowerShell script or override execution policy. Actual8766 write/two-root operator approval and live owned lifecycle evidence are recorded in VALIDATION.md.


## Dev.25 local diagnostics and product scope
Enter the existing local HTTP MCP URL supplied by the external application; no source code, process ID or application modification is required. Test connection checks unauthenticated MCP initialize on that exact endpoint and reports native authentication required when applicable. It never calls tools or follows redirects. A TCP listener alone is not MCP acceptance. Progress and actual results are shown beside the project controls. The currently deployed static route approval is still a private pilot architecture. Self-service enrollment, multiple simultaneous routes and per-resource OAuth automation remain implementation work. Do not claim arbitrary new projects can connect yet.


## Dev.26 private HTTPS transport
With dynamic_transport:true in the private management config, signed-in users can connect saved loopback HTTP MCP endpoints through authenticated outbound WSS. No SSH account, adapter certificate or operator approval per reservation is required. Enter the existing native bearer only if the application uses one; it stays in client memory for the sign-in and is not sent to the relay. Other native authentication schemes are not implemented in this preview. Test connection can check the native MCP initialize response through the private tunnel. The tunnel is not yet an automatically published OAuth-protected public MCP route. The old public gateway and configuration are independent and must not be weakened. Since 2026-12-23 `/api/v1` is no longer limited by source address, by owner decision, because users have changing addresses. Every route there requires a valid sign-in. A dedicated authenticated tunnel proxy should have independent connection capacity so long-lived WSS does not exhaust the management HTTP pool. See internal/reverse and internal/management/reverse_test.go for bounded traffic and owner checks.
