# Automatic public OAuth - dev.27

For an existing account reservation, Connect opens the outbound HTTPS tunnel. The public project URL supplies its own protected-resource metadata. A single delegated Keycloak client serves all projects. No source modification, per-project SSH account, or native credential transfer is required.

The broker implements a ChatGPT public OAuth client, restricted to the exact stable callback, S256 PKCE, resource indicators, browser-bound state, explicit owner consent and one-time authorization codes. Access tokens expire in 10 minutes; refresh tokens rotate and expire in 30 days. Only token hashes are stored in PostgreSQL. Every MCP request checks the exact account, project and current reservation revision. Native access is the full access provided by the selected local application's existing permissions, not a claim of read-only access. A disconnected tunnel returns 503. Edits and deletion invalidate stale grants by revision and route lookup. New connection after reconnect may reuse a still valid grant for the same revision. No native credential leaves the desktop.

Deployment: configure a single confidential Keycloak client yakrelay-oauth-broker in the existing realm, exact HTTPS callback /oauth/callback, authorization code only, S256 PKCE, audience mapper for its own client ID. Store its secret outside Git as an owner-only file. Enable dynamic_transport and set oauth_broker_secret_file in management.json. Back up the database and run manage migrate before restarting the management service. Since 2026-12-23 `/api/v1` is no longer limited by source address, by owner decision, because users have changing addresses. Every route there requires a valid sign-in. Keep separate connection pools. Caddy should expose only exact OAuth endpoints, path-specific protected-resource metadata and canonical /account/project/mcp routes to the broker. Do not expose identity-provider administration. Preserve the legacy configuration for rollback; the new broker has a different issuer, so old manually issued tokens require reauthorization when the route is migrated.

The existing modern tools compatibility bridge is retained for legacy MCP origins. This preview does not claim full modern MCP methods or arbitrary native auth schemes. Only the stable ChatGPT callback is supported; no wildcard redirects. Test actual provider login/consent, token exchange and real MCP before claiming acceptance.


Dev.28: consent HTML uses same-origin referrer policy; callback and all other OAuth responses retain no-referrer. Regression checks verify valid same-origin consent and reject null or untrusted Origin.

Dev.29: the identity callback redirects to a separate same-origin consent GET, with a short-lived browser-bound key. The callback retains no-referrer; the consent page sets same-origin in both header and document metadata. POST requires the exact public Origin. Expired or rejected consent displays reconnect instructions. Restarting the service invalidates in-flight browser flows; start a new connection in ChatGPT.


Dev.30: distinguish browser binding, expired/used session, changed project, rejected Origin and temporarily offline tunnel. Offline before approval preserves a valid consent for its original lifetime. Strict Origin, PKCE, owner and revision checks retained. Real ChatGPT acceptance pending.


Dev.31: the consent POST returns a no-store, no-referrer HTML document. A nonce-bound script navigates to the registered callback, with a manual link as fallback. The form remains same-origin and the completion page permits no form submissions. Authorization code and state remain bound to the existing flow; token outcome logs contain fixed reason codes only.


Dev.43 diagnostics: `journalctl -u yakrelay-management.service` records classified routes, request IDs, status, duration, cancellation and independent flow IDs across identity redirect, owner check, consent and code exchange. OAuth registration additionally records `registration_accepted` with fixed client class, or `registration_rejected` with a fixed category: `method_query_or_content_type`, `redirect_or_metadata`, `grant_type`, or `response_type`. Filter with `journalctl -u yakrelay-management.service --since '10 minutes ago' | grep public_oauth`. No raw queries, redirect URLs, tokens, cookies, RPC payloads or credentials are intentionally logged. Windows persistent diagnostics: %LOCALAPPDATA%/YakRelayClient/logs/operations.log (2 MiB rotation, one backup). Successful status polls are suppressed; errors logged.


Dev.33: local MCP client bearer and public OAuth bearer are separate credentials. A local 401/403 is reported as a native authorization denial, not a fresh public OAuth challenge. Connect/reconnect checks native initialize; bridge and reverse client record status without payloads or token values.


Dev.34 native authorization candidate: separate from public ChatGPT OAuth. Native protected-resource metadata must match exact selected origin; one issuer, PKCE S256, dynamic public registration and same-issuer endpoints. External HTTPS metadata and exchanges restrict dialled addresses to public IPs, no redirects or proxy. Native authorization tokens stay in desktop memory, refresh per request, and are not sent to relay. Unsupported providers fall back to app-supplied connection key. Build/security verification pending; not deployed.

Dev.34 configuration import supports explicit user-selected JSON with matching endpoint and Bearer header/token, or an explicitly selected local configuration containing matching port and token. No file upload or disk discovery. Cancel pending browser authorization on project disconnect/edit/delete. Tests added, execution pending.
