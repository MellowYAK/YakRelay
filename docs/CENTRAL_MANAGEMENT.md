# Central account and project management — development API

Dev.5 adds an opt-in, separately started loopback management API using PostgreSQL and Keycloak. It is not a replacement for the existing pilot registry or an embedded password engine. The pilot registry remains untouched until a verified migration to the authoritative management/device model is available. Existing EXAMPLE USER pilot record is not a central login account.

## Prerequisites and deployment boundary

Use the existing non-root VPS deployment, git pull --ff-only and serverctl.sh update --restart. The default systemd unit is unchanged and does not start the central API. The existing public Caddy 503 and private pilot must remain intact. On the current approximately 1 GiB VPS, assess memory/storage first. Do not deploy Keycloak and PostgreSQL if capacity cannot support them; use an isolated test environment or obtain approval to increase resources. Select and verify patched supported upstream releases and digests before use. Do not invent deployed versions.

The following is a configuration contract for an isolated acceptance setup, not a verified installation recipe.

- PostgreSQL: separate database and limited role owned by the YakRelay deployment, loopback only. Do not use the database superuser or a remote database fallback. The DSN file is owner-only, outside Git; use explicit local connection settings, e.g. sslmode=disable only for dedicated local loopback. Never log its content.
- Keycloak: realm yakrelay, issuer https://relay.example.com/auth/realms/yakrelay. Configure exact external HTTPS issuer and loopback private backend. Client yakrelay-desktop is public, authorization-code flow, mandatory S256 PKCE, exact redirect http://127.0.0.1:18779/oauth/callback, no wildcard redirects, no password/direct-access grant. Client yakrelay-management is confidential and authorized to introspect desktop access tokens. Add audience yakrelay-management to desktop access tokens. Check actual introspection response includes active, iss, sub, azp=yakrelay-desktop, aud, exp and typ=Bearer. Fail closed if not. No public registration initially; provision only approved accounts.
- Management API: opt-in loopback listener, e.g. 127.0.0.1:18780. Caddy may expose only reviewed management and OIDC paths after isolated security tests and capacity checks. Do not expose FRP or MCP; keep the public MCP path 503. Restrict token/password logs and configure rate limits before public use.

Example config (paths only, no secrets):

```json
{
  "public_base": "https://relay.example.com",
  "issuer": "https://relay.example.com/auth/realms/yakrelay",
  "dsn_file": "/home/yakrelay/.config/yakrelay/management-dsn",
  "secret_file": "/home/yakrelay/.config/yakrelay/management-oidc-secret",
  "listen": "127.0.0.1:18780"
}
```

Keep the config and secret files outside code release directories with owner-only permissions. Create PostgreSQL and Keycloak through official administration, not by storing an application password in source. Before running migration, back up the dedicated database. Run as yakrelay using the current server binary:

```bash
BIN="$HOME/.local/share/yakrelay/current/yakrelay-server"
CFG="$HOME/.config/yakrelay/management.json"
"$BIN" manage migrate "$CFG"
"$BIN" manage provision "$CFG" "<actual-Keycloak-subject>" EXAMPLE USER
"$BIN" manage serve "$CFG"
```

Create EXAMPLE USER in Keycloak through the administrator UI/approved local tooling; generate initial credentials locally, require password change, never include them in a report. Obtain actual subject UUID from Keycloak; do not guess or reuse pilot slug as identity. Provision is idempotent for the same subject and slug, and rejects conflicting identities. A second user must receive a separate verified subject and slug. Later signup/invitations are not implemented.

API: GET /api/v1/me, GET /api/v1/projects, POST /api/v1/projects with JSON name and local_url. Access token is checked against the configured issuer, audience and authorized party through introspection for every request. PostgreSQL owns user-scoped reservations; repeated same project/URL is idempotent, conflicting local URL is rejected, quota 128 per account. Addresses are reserved, not published, and no server request launches a local process. The existing pilot route and management reservation are not automatically synchronized. Device assignment, ownership transfer, actual tunnel creation, grant/revoke, registration flow and automatic migration remain pending.

## Acceptance

- Run go vet ./... and go test -count=1 ./...; test live PostgreSQL migration and two account subjects, duplicate conflict, cross-user isolation, restart persistence and backup/restore.
- Configure isolated Keycloak realm and verify actual authorization-code+PKCE flow, exact issuer/audience/client, token expiry, inactive/wrong-audience token denial, local callback and desktop login. Test first EXAMPLE USER then another isolated account. Verify no password/token logging.
- Verify actual client reservation of independent MCP server via the API; compare with existing pilot without deleting/replacing it. Do not claim live MCP.
- Verify existing headless liveness and rollback and external 503 are unchanged. Public authentication ingress needs separate acceptance and security review.

Live PostgreSQL, Keycloak, desktop sign-in, token refresh, persistent login and actual transport synchronization are not verified in dev.5. Shared pilot token is not production admission.

## Constrained dev.7 deployment checkpoint
The approved2GiB swap allowed measured low-load deployment of PostgreSQL16/Keycloak26.8.2. See docs/VALIDATION.md for exact limits, observed footprint and test scope. Services yakrelay-keycloak and yakrelay-management are enabled; backend sockets remain loopback. Reviewed central paths were operator-source-allowlisted at Caddy until 2026-12-23; now each `/api/v1` route relies on its required sign-in, with body/concurrency bounds and provider brute-force protection; general public management/MCP acceptance remains open. EXAMPLE USER is provisioned using the actual provider subject. The first installed-client login requires the owner to replace the temporary password; no central independent MCP server reservation is claimed before that test. Preserve the independent pilot registry. Runtime units, DSNs, credentials and certificates remain outside Git.
