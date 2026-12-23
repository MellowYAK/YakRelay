# Changelog

## 0.1.0-dev.45 - 2026-12-23
- Tray: check GitHub Releases for a newer version shortly after start and every 6 hours, and offer to install it. Installing needs one click, verifies the published SHA-256 and the package checksums, keeps the previous version and restarts the client. Automatic checking can be turned off in the tray menu.
- Owner Git tool: build a client package and publish it as a GitHub release, as separate actions from Push, in the window and the command line. A published version is never replaced, and publishing waits for the GitHub checks.

## 0.1.0-dev.44 - 2026-12-23
- Sign-in: allow 30 minutes, matching the server, instead of 5. Changing a required password no longer outlasts the local limit. Several sign-in tabs can be open at once, each with its own one-time state and PKCE verifier. A rejected return shows the reason instead of "invalid login state", and the log records it.
- Tray: show the installed version. Earlier releases displayed dev.40 regardless of version.
- Tray: opening an updated client while another version runs offers to replace it.
- Tray: add "Copy dashboard address" for opening the dashboard in another browser.

- Owner Git window (2026-12-23, no product code change): YakRelay-Git.cmd shows local and GitHub versions, changed files, waiting commits and history, with Pull, Commit, Push and a combined Commit & Push. No force push, no overwriting of local changes, and secrets, private configuration, logs and binaries are refused. It never deploys the server or builds the client. YakRelay-Git-CLI.cmd offers the same actions and checks without questions, for scripts and agents.

## 0.1.0-dev.43 - 2026-12-18
- Owner deployment tooling (2026-12-23, no product code change): Deploy-Server and Rollback-Server build locally and update the server over SSH with checksums, history and automatic recovery.
- Add a distinct, fixed Claude OAuth client and its published callback to the public MCP broker. Preserve the existing ChatGPT client, project owner checks, PKCE S256 and native origin authorization.
- Record registration acceptance or a fixed rejection category with the existing request ID, HTTP status and duration. Request bodies, redirect URLs, codes and tokens are excluded from logs.
- Local management tests and Go vet passed. Live Claude sign-in and server deployment remain pending the security release gate.

## 0.1.0-dev.42 (security candidate)
- Device-owner configurable operational quotas through local UI, CLI and local stdio MCP; no remote settings endpoint.
- Device-local immutable endpoint approval, dashboard self-target rejection, bounded vault reads, privacy isolation, HTTPS redirect refusal and client-side traffic limits. Security release gates remain open pending evidence.

## 0.1.0-dev.41
- Client-only live connection traffic: active operations, body bytes in/out, sampled rate and bounded recent request metadata. No payload capture, credentials, analytics upload or wire protocol changes. See docs/LOCAL_TRAFFIC_MONITOR.md.

## 0.1.0-dev.34 (source candidate; not built or deployed)
- Discover application OAuth through MCP resource and issuer metadata, with public client registration, browser approval, PKCE and local token refresh.
- Block new HTTPS tunnel on failed native MCP preflight; reveal connection key only when needed. No application-specific source or secret-file discovery.

## 0.1.0-dev.33
- Report native MCP authentication denial separately from public OAuth; log native response status and bridge stages without credentials.
- Native MCP preflight on HTTPS connect/reconnect with clear guidance for protected applications.

## 0.1.0-dev.32
- Secret-free operational request status/duration logs and correlated OAuth flow milestones; persistent rotated desktop diagnostics.
- Includes dev.31 browser handoff fix.

## 0.1.0-dev.31
- Complete OAuth consent as a same-origin document before navigating to the registered ChatGPT callback; retain a manual continuation link and strict CSP.
- Add secret-free token exchange outcome logging.

## 0.1.0-dev.30
- Professional OAuth consent and clear single-submit progress.
- Preserve valid consent during temporary tunnel outage; reason-specific diagnostics.
- Animated, automatically refreshed connection state.

## 0.1.0-dev.29 - 2026-12-13
- Redirect provider callback to a fresh browser-bound consent document; reject missing, null and foreign POST Origin. Show recovery guidance for expired or rejected consent. No change to native permissions, PKCE or explicit owner approval.

## 0.1.0-dev.28 - 2026-12-13
- Fix browser consent POST rejected by the no-referrer policy. Preserve strict cross-origin denial, state, cookie and PKCE checks.

## 0.1.0-dev.27 - 2026-12-13
- Add a resource-bound OAuth authorization broker for owner-connected HTTPS tunnels, using delegated Keycloak identity and explicit project consent.
- Add protected-resource metadata, S256 authorization code exchange, hashed PostgreSQL grants, refresh rotation and public MCP forwarding.
- ChatGPT stable callback only in this preview; native permissions are unchanged.

## 0.1.0-dev.26 - 2026-12-13
- Add authenticated outbound HTTPS/WebSocket reverse transport for saved local HTTP MCP endpoints without SSH enrollment.
- Support independent simultaneous routes, bounded streams, account/owner and reservation revision checks, lease renewal and revocation.
- Keep optional local MCP bearer in client memory during sign-in; authenticate local tests without sending native credentials to the relay.
- Make OpenSSH preparation optional. This preview provides private self-service transport; automatic public resource OAuth provisioning remains open.

## 0.1.0-dev.25 - 2026-12-13
- Probe the existing local HTTP MCP endpoint with an actual initialize request, independently of relay approval and without source/PID access.
- Distinguish native authentication requirements, unsupported endpoints, and invalid MCP responses.
- Display immediate action feedback, suppress repeated submissions and show the actual result beside the project controls.
- Clarify the remaining static enrollment limitation; no source changes to connected applications.

## 0.1.0-dev.24 - 2026-12-13
- Remove application-specific examples from the dashboard, public documentation and generic test fixtures.
- Retire the optional application-specific integration fixture from the public source tree. Existing private reservations and deployed MCP applications remain unchanged.

## 0.1.0-dev.23 - 2026-12-13
- Refresh desktop access tokens in memory and retain authorized transport across token rotation.
- Bind background authorization to the active server/account; stop owned workers on dashboard shutdown.
- Contain the tray-owned dashboard process tree in a Windows Job Object, require startup handshake, and avoid duplicate startup attempts.

## 0.1.0-dev.22 - 2026-12-13
- Add an authenticated, exact-route MCP 2026 tool compatibility path inside the existing gateway for approved legacy origins. `server/discover`, `tools/list` and `tools/call` use a short-lived native MCP session over the existing pinned OpenSSH adapter. OAuth identity, project owner, reservation, write scope and native credentials remain separate.
- ChatGPT's first request was confirmed as standard `server/discover`; independent MCP server 8766 returned400 because it supports the older initialize flow. Live ChatGPT tool and call acceptance is pending deployment.

## 0.1.0-dev.21 - 2026-12-13
- Expand secret-free MCP method classification to standard request names and a truncated method fingerprint. This keeps arguments, tokens and arbitrary method text out of logs while diagnosing ChatGPT's native 400.
- Dev.20 confirmed ChatGPT's first authorized JSON-RPC request is outside initialize/tools/list/initialized; the native origin returned400.

## 0.1.0-dev.20 - 2026-12-13
- Classify only recognized MCP JSON-RPC method and date-shaped protocol version after the existing bounded request read. This diagnoses the live native 400 without recording tool arguments or credentials.
- With the approved SSH tunnel active, ChatGPT's authorized POST reached the native origin and returned HTTP 400. Tool discovery and full acceptance remain open.

## 0.1.0-dev.19 - 2026-12-13
- Record only the approved MCP request method and protocol header presence in gateway diagnostics. This identifies the native 400 without logging credentials, request bodies or user paths.
- ChatGPT MIKE OAuth reached the gateway and the approved origin, which returned HTTP 400; tool discovery remains blocked pending protocol diagnosis.

## 0.1.0-dev.18 - 2026-12-13
- Add secret-free MCP gateway and upstream status diagnostics to identify why ChatGPT tool refresh fails after successful MIKE OAuth connection. No request bodies, tokens or private endpoints are logged.
- Dev.17 public HTTPS route and owner/invalid-token rejection were verified; ChatGPT connected MIKE but did not discover tools. End-to-end MCP acceptance remains open.

## 0.1.0-dev.17 - 2026-12-13
- Fix Keycloak introspection for the dedicated MCP resource client whose exact client ID is a URL. Send that client's credentials in the HTTPS form body; retain Basic authentication for existing management clients.
- Real OAuth authorization issued the exact resource audience and approved write scope. The prior gateway returned 401 because a URL client ID contains a colon and cannot be used unencoded as a Basic username. Public MCP and ChatGPT acceptance remain pending until the updated gateway is verified.

## 0.1.0-dev.16 - 2026-12-13
- Require an explicit MCP write scope for a write-capable approved origin. OAuth discovery and token checks use the same scope. The private gateway remains closed to the public until full acceptance.

## 0.1.0-dev.15 - 2026-12-13
- Allow the private MCP gateway to use a dedicated resource secret for introspection as its exact public MCP URL client ID, preserving Keycloak audience checks. Existing management authentication remains unchanged.
- Real isolated OAuth PKCE issued exact resource audience; dedicated introspection active=true and wrong resource token request400 invalid_target verified. Full public/ChatGPT acceptance remains pending.

## 0.1.0-dev.14 - 2026-12-13
- Replace runtime PowerShell script preflight with compiled private-file ACL validation and the built-in Authenticode cmdlet (including Windows catalog signatures). No script execution-policy override.
- Verify effective official OpenSSH options directly; preserve strict host-key verification and owned Job Object lifecycle.
- Keep harmless Job Object test child console-free to avoid stale Windows Terminal tabs after temporary test cleanup. Real SSH keeps visible-console semantics.
- Actual approved8766 dashboard connect/disconnect/reconnect, automatic retry after owned SSH interruption, private MCP initialize/tools/list/project-status and disposable edit/delete verified. Public OAuth/ChatGPT remains pending.

## 0.1.0-dev.13 - 2026-12-13
- Add functional Connect, Disconnect, Reconnect, Test connection, Copy URL and lifecycle logs to the project dashboard.
- Add owner-scoped actual private TLS/MCP initialize checks with explicit approval and binding revision, origin, certificate and bridge digest fencing.
- Add Windows-owned OpenSSH and local TLS adapter lifecycle, bounded retry, periodic authorization, session-expiry shutdown and process Job containment.
- Existing operator enrollment required; live dev.13 SSH, automatic reconnect over WAN and public MCP OAuth remain unverified.

## 0.1.0-dev.12 - 2026-12-13
- Add project edit and confirmed delete in the desktop dashboard and owner-scoped central API.
- Separate display name from URL name; allow local MCP URL changes and refresh of reservations.
- Add additive PostgreSQL revision migration and enforce explicit approved binding revision in the MCP gateway.
- Live VPS migration and isolated authenticated HTTPS CRUD verified; existing MIKE/independent MCP server preserved. Windows dev.12 MIKE sign-in and disposable dashboard create/edit/reload/delete verified.
- Private SSH MCP and manual reconnect verified; public MCP OAuth and automatic lifecycle remain pending.

## 0.1.0-dev.11 - 2026-12-13
- Correct Windows double-click setup command line endings before publishing the first prebuilt preview package.
- Preserve dev.10 prerequisite and restricted SSH pilot behavior.

## 0.1.0-dev.10 - 2026-12-13
- Add double-click Windows package setup with optional official OpenSSH Client feature installation after explicit consent.
- Add restricted, operator-provisioned OpenSSH pilot command and no-network configuration validation. Public transport and FRP classification remain unresolved.

## 0.1.0-dev.9 - 2026-12-13
- Package a read-only Windows FRProxy security diagnostic and vendor-review guide; show the supported resolution in the desktop service status.
- Preserve antivirus protection and existing transport restrictions. This release does not clear the FRP PUA classification or enable public MCP.

## 0.1.0-dev.8 - 2026-12-13
- Deployment checkpoint: exact dev.8 server verified; existing central services and swap active. Windows Defender FRProxy classification identified; first managed MCP/ChatGPT connection remains blocked and unpublished.
- Add private MCP OAuth protected-resource discovery, dedicated resource audience/scope verification and central owner/reservation checks.
- Add distinct bridge credential and TLS-pinned managed adapter that keeps the native MCP bearer local.
- Add single-device FRP admission hook and mandatory-hook config generators, explicit heartbeat, RunID and exact TCP proxy/port checks.
- Add operator compare-and-set rebind for approved local origins without changing the public URL.
- Go tests and official frps config syntax verification passed; live admission, real MCP OAuth/FRP/WAN and ChatGPT remain unverified. See docs/MANAGED_MCP_PILOT.md.

## 0.1.0-dev.7 - 2026-12-12
- VPS operational checkpoint: persistent 2 GiB swap, constrained PostgreSQL/Keycloak, real MIKE provisioning and isolated live PKCE/API/database tests. First MIKE browser password change/client reservation pending.
- Isolated Linux FRP WSS two routes, reconnect and wrong-CA denial passed with private Caddy TLS termination; public MCP/admission remain unaccepted. No client reinstall or application code change.
- Add About and release history to dashboard and Windows tray.
- Display installed client version and recorded local installation date/time; embed this Git changelog in the binary.
- Preserve prior version packages; include dev.6 login correction.

## 0.1.0-dev.6 - 2026-12-12
- Fix same-origin browser form submission while continuing to reject null, missing and foreign origins.
- Use a nonce-protected navigation page for OIDC login handoff with no external referrer.
- Real isolated Chrome click test reached a synthetic identity provider with PKCE; dev.6 installed locally. Live Keycloak login remains unverified.

## 0.1.0-dev.5 - 2026-12-12
- VPS updated to exact d55ecea with headless liveness and unchanged pilot/HTTPS configuration. Central deployment stopped at the 961 MiB/no-swap capacity gate; live central login and reservation remain NOT_RUN.
- Windows tray launcher, local browser dashboard, per-user versioned installer and desktop shortcut.
- Opt-in PostgreSQL management API, Keycloak introspection, explicit account provisioning, owner-scoped project reservations and local PKCE login flow.
- Actual local dashboard HTTP 200 and owned-child shutdown, installed tray process and shortcut verified. Central live login/database, FRP, public routing and persistent session remain pending.

## 0.1.0-dev.4 - 2026-12-12
- Add explicit manual pilot registry, MIKE initialization, stable project routes, unique private ports and digest validation.
- Add bearer-checked loopback edge, pinned TLS local adapter and FRP client/server configuration generation.
- Pin FRP 0.72.0 upstream asset digests; actual frps verify passed, frpc launch denied by Windows.
- Actual independent MCP server read-only MCP fixture round trip passed through direct loopback edge/adapter, no FRP or WAN.
- Record central user/database and local client UI contract; public relay and login remain unimplemented.

## 0.1.0-dev.3 - 2026-12-12
- Explicit headless start, default headless, legacy serve-dev alias retained.
- Development systemd unit uses headless; add CLI service lifecycle, logs, health and configuration summary.
- Unsupported web UI and connection registry report unavailable rather than fabricated state.
- Local Windows live headless health and readiness tested; Linux cross-build passed. No VPS deployment or relay readiness.
- Subsequent Linux VPS validation: verified Go archive, non-root source install, existing headless user service, lifecycle/crash recovery, private persistent journal, loopback health 200/readiness 503 and rejected public listener/UI. No relay readiness; see docs/VALIDATION.md. Deployment documentation expanded; application version unchanged.
- Live GitHub commit update, rollback, re-update and no-op restart passed with unchanged synthetic config/state hashes. A temporary systemd startup failure confirmed automatic restoration of the previous release; test override removed. These are same-version development commits, not real database recovery.

## 0.1.0-dev.2 - 2026-12-12
- Add non-root Linux install/update/status/rollback from a clean Git commit snapshot, isolated versioned releases and atomic current pointer.
- Preserve persistent config and state outside releases; failed builds keep the active release unchanged.
- Add optional development systemd user service and liveness-checked restart path; actual systemd acceptance pending.
- Linux fixture verified update/rollback and unchanged dummy config/data hashes; real account database and public relay remain unimplemented.
- Graceful SIGTERM support for Linux server.

## 0.1.0-dev.1 — 2026-12-12
- Initialize the independent YakRelay source repository from the existing GitHub main branch.
- Establish product contract, component registry, engineering gates, development and security policies.
- Add versioned CLI, local HTTP(S) origin validation, and explicit loopback TCP diagnostics.
- Add independent server entry point and loopback-only health endpoints (not-ready until relay exists).
- Add unit tests for permitted and rejected origins, CLI diagnostics, shared version and server health.
- No FRP tunnel, external endpoint, OAuth, dashboard, installer or public deployment implemented.

All future entries must distinguish implementation, actual verification and release/acceptance. Do not label a feature working solely because code exists.

### Subsequent dev.4 deployment evidence
- Update existing VPS and initialize persistent MIKE/independent MCP server pilot configuration; preserve HTTPS503 and prior releases.
- Dedicated native-authenticated read origin and adapter direct MCP tests pass. Linux FRP configuration verification passes; isolated WSS traffic fails, Windows client restriction remains. No public endpoint acceptance.

### Dev.11 operational evidence � 2026-12-13
- Deploy exact dev.11 and provision a dedicated restricted SSH identity; verify actual read-only MCP through foreground OpenSSH.
- Replace only incompatible read-only independent MCP server8767 runtime with installed0.1.0a8. Preserve native credentials and8766.
- Full OAuth gateway, clean Windows and GUI lifecycle not accepted; no application version/binary changes in this checkpoint.
