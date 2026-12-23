# Progress — 0.1.0-dev.5 (2026-12-12)
P0 bootstrap: client CLI, separate loopback-only development server, version, public docs, component map. Windows unit tests and both OS builds passed; details in docs/VALIDATION.md. Go toolchain pinned; full G0 dependency inventory/SBOM open.
G1 FRP isolated data-plane proof: NOT_RUN.
G2 managed MCP and real client compatibility: NOT_RUN.
G3 native OAuth, SSE/STDIO, installation, restore, and UI: NOT_RUN.
G4 hosted service: NOT_RUN; NO_GO.
Next: dependency lock and isolated two-tenant FRP admission proof. No existing product or production service migration.

OPS-02 partial: Linux source install/update/rollback, separate state/config paths and fixture-tested preservation. Linux VPS source installation and systemd lifecycle/crash recovery passed on 2026-12-12. Actual database backup/migration and production installer remain NOT_RUN.

Headless process and CLI lifecycle commands implemented; UI and data-plane connections remain NOT_STARTED. Windows and Linux VPS live headless HTTP checks passed. The VPS uses the existing user unit, a locked non-root account, linger, persistent user journals and loopback-only listening. Health 200 and expected readiness 503; stop/start/restart and recovery after SIGKILL passed. Live GitHub update/rollback/re-update/no-op and automatic recovery from an injected startup failure passed, with unchanged synthetic configuration/state hashes and verified running executable paths. Temporary test files/override removed. Same product version, distinct Git commits; no real database recovery. Host reboot NOT_RUN. No public deployment, active MCP tunnel or parent capability acceptance.


Dev.4: pilot registry, bearer edge, TLS adapter and FRP config generation implemented. Go tests and actual loopback independent MCP server MCP fixture passed. FRP server syntax passed; frpc launch denied (no bypass). G0/G1/G2/G3/G4 remain OPEN; no public ingress. Central account DB/login/sync and local UI not started. Next: isolated Linux FRP/WSS proof and authenticated admission before exposing route.

Dev.4 deployment: exact requested commit installed on VPS; owner and independent MCP server route registered. Dedicated read-only local independent MCP server origin and pinned adapter tested directly. Linux FRP verify passed, isolated WSS traffic failed; Windows client denial preserved. FRP/MCP-over-FRP/reconnect NOT_VERIFIED; public 503 unchanged. See docs/VALIDATION.md.


Dev.5: installed Windows desktop tray and local browser UI; account/project reservation API and OIDC/PKCE source implemented. Actual Windows process, shortcut and local HTTP smoke passed; Go tests cover mocked OIDC/tenant isolation/UI guards. Live PostgreSQL, Keycloak, central sign-in, persistent token refresh, device enrollment/FRP and public MCP not accepted. Existing dev.4 VPS and pilot untouched.

Dev.5 VPS: exact d55ecea deployed; existing client package verified without reinstall. PostgreSQL/Keycloak not installed:961 MiB total,603-621 MiB available, no swap. Central owner/login/project reservation acceptance blocked on capacity; pilot and public 503 preserved. See dev.5 VPS capacity checkpoint in docs/VALIDATION.md.


Dev.6/dev.7: corrected browser login form/handoff, kept strict local origin/PKCE controls. Actual isolated Chrome button regression passed on both versions. Dev.7 installed, About HTTP verification of installed version, release history and actual timestamp passed. Prior pilot remained running. Server is still dev.5 at latest reported deployment; central provider/database capacity gate and FRP WSS failure remain. Swap not configured by this work.

Dev.7 VPS checkpoint: exact requested release installed, 2 GiB persistent swap active. Limited PostgreSQL/Keycloak and management API run privately; real owner provisioned. Isolated real PKCE, account isolation, conflict and restart tests passed; installed-client first owner login/password change and independent MCP server reservation pending manual step. Linux WSS two-route/reconnect/TLS denial passed, public MCP remains503 and full gates OPEN. See latest docs/VALIDATION.md checkpoint.


Dev.8: private OAuth MCP resource discovery/owner gate, bridge credential and local native-token adapter, single-device FRP admission and config generators implemented. Actual Go tests and upstream frps verify passed. No real Keycloak MCP client, database rebind, live hook WSS, WAN or ChatGPT acceptance yet. Existing dev.7 central service and desktop session preserved; public ingress must remain gated.

Dev.8 server exact requested release independently verified; central services active and public MCP503. Windows Defender PUA:Win32/FRProxy (335323) blocks frpc; no bypass. Full managed MCP/ChatGPT acceptance NOT_RUN; see latest VALIDATION checkpoint.


Dev.9: read-only transport security diagnostic and vendor review guide added. Active FRProxy PUA remains BLOCKED_SECURITY_POLICY. No bypass or public route change.


Dev.10 adds optional Windows-native OpenSSH prerequisites and restricted SSH pilot scripts, independent of blocked FRP. Actual private server acceptance, clean-machine missing-feature test and signed public release remain open.


Dev.11 supersedes unpublished dev.10: correct double-click setup batch line endings; rebuild and revalidate immutable release.

Dev.11 VPS and restricted device identity provisioned. Foreground Windows OpenSSH carried actual managed-adapter MCP calls; shell/wrong-port denied. independent MCP server8767 schema compatibility repaired using already installed0.1.0a8;8766 preserved. Full OAuth/public, GUI lifecycle and clean Windows acceptance remain pending. See latest VALIDATION checkpoint.


Dev.12: project management UI and owner-scoped PUT/DELETE implemented. Revision pin prevents reuse of stale route approvals. Mock API/UI/gateway tests passed. Live migration, deployed CRUD, SSH lifecycle and OAuth remain unverified.

Dev.12 deployed exact3bdea48: private backups, disposable live PostgreSQL migration test, production additive migration and authenticated HTTPS CRUD/isolation/restart/delete passed. Existing owner/independent MCP server/pilot/SSH preserved. Installed dev.12 interface reaches Keycloak; actual owner sign-in/dashboard CRUD pending. Private SSH MCP/manual reconnect passed; central8766 versus approved read8767 blocks unchanged independent MCP server gateway approval. No public MCP or automatic reconnect claimed. See live dev.12 VALIDATION checkpoint.

Dev.12 follow-up: actual owner-signed-in installed Windows interface passed disposable reservation creation, display/slug/origin editing, reload persistence and confirmed deletion. Existing independent MCP server remains unchanged at8766; pending transport displayed accurately. OAuth MCP/public and automatic SSH lifecycle remain open.


Dev.13: functional dashboard connection controls, owned Windows SSH supervisor, bounded retry, actual private status and initialize probe, exact binding approval checks. All nine packages passed. Live new lifecycle and public OAuth pending operator deployment; existing 8766 reservation unchanged.

Dev.14 live checkpoint: dev.13 deployed; exact8766 write/two-root access explicitly approved by operator. Runtime script-policy failure repaired without changing policy; actual dashboard owned connect/disconnect/manual+automatic reconnect and private authenticated MCP passed. Disposable edit/delete passed; public OAuth/ChatGPT remains pending. Details in VALIDATION.

Dev.15: dedicated resource introspection resolves actual Keycloak audience-check incompatibility without disabling security. Real PKCE resource audience/introspection and wrong-resource token400 verified; public gateway/ChatGPT not yet accepted.

Dev.16: repaired gateway OAuth scope mismatch for approved write origin. Private gateway checked; public route remains closed pending actual authorization acceptance.

Dev.17: fixed exact-URL resource client introspection authentication after real Keycloak token issuance revealed gateway401. Code deployed only after Go checks; public route stays closed until live owner/MCP acceptance.

Dev.17 live: exact commit de73252929fe1053095206e2f6b2150e9ec1365c deployed. Caddy now routes only the approved MCP URL and resource metadata to the loopback gateway; unknown MCP and Keycloak Admin remain503. Actual OAuth with approved write scope passes; isolated nonowner403, bad token401. ChatGPT created the YakRelay independent MCP server plugin and lists owner as connected. Windows dev.17 installed and activated, private initialize passed after re-sign-in and Connect. ChatGPT tool refresh and actual project_status still fail; no end-to-end acceptance yet. Dev.18 adds secret-free operational diagnostics to locate that failure.

Dev.18 live: ChatGPT Refresh tools reached the gateway with authorized owner token and the approved upstream returned400. Dev.19 adds method and protocol-header presence classification to isolate the native HTTP400. No full tool discovery accepted yet.

Dev.19 live: authorized ChatGPT POST included JSON, event-stream Accept and MCP protocol header with no session ID; approved origin returned400 while SSH listener was active. Separate client session expiry also stopped the tunnel after a few minutes. Dev.20 records only recognized JSON-RPC method/version to isolate the native rejection. Client token refresh and transport continuity remain pending.

Dev.20 live: exact commit c1ef068d2914f06e1b4db57f4ce37d27ca669dae installed; ChatGPT's first authorized JSON-RPC request was not initialize, tools/list or initialized and native independent MCP server returned400 while the SSH loopback listener was active. Dev.21 broadens safe method classification; no public MCP tool call accepted yet.

Dev.21 live: exact commit39a4db90338131b8b2a6f163cf55b99918e485f2 installed. Request fingerprint identified standard MCP server/discover; the approved independent MCP server origin supports the legacy initialize protocol. Dev.22 adds a bounded generic tool compatibility path inside the existing authenticated gateway. Actual ChatGPT acceptance still pending.


Dev.23: desktop refresh and tray lifetime repair. Live deployment evidence recorded separately after verification.


Dev.24: product-independent examples and test fixtures; original pilot evidence archived privately. No existing reservation or origin changed.


Dev.25: generic endpoint diagnostic and immediate/inline action feedback. Self-service dynamic device enrollment, multiple active routes and resource OAuth provisioning still require implementation; no existing reservation changed.


Dev.26: self-service private HTTPS transport implemented, real two-route TLS fixtures and owner-authenticated MCP initialize passed. Public resource OAuth and production WAN acceptance remain separate. Existing public route authorization unchanged.


Dev.27 implements automatic OAuth publication for generic owner-connected HTTP MCP projects, delegated identity, project-bound tokens and existing compatibility bridge. Live deployment evidence recorded separately.


Dev.28: consent HTML uses same-origin referrer policy; callback and all other OAuth responses retain no-referrer. Regression checks verify valid same-origin consent and reject null or untrusted Origin.


Dev.30: consent recovery and live dashboard status implemented. Real browser owner acceptance remains pending.


Dev.30 deployment: exact implementation commit 0d7c0e7 installed on Linux and Windows, mandatory checks passed. Actual browser owner and ChatGPT MCP acceptance remain pending. See docs/VALIDATION.md.


Dev.31: live dev.30 server recorded consent approval but Chromium blocked its external form redirect under form-action self. Replace the redirect with a secure same-origin completion page and callback navigation. Live ChatGPT acceptance pending.


Dev.32: add operational logging for desktop, connection state, management API and public OAuth/MCP; includes dev.31 browser fix. Successful periodic status polls are intentionally suppressed. Live acceptance pending.


Dev.32 deployed on Windows and Linux from 7dac31f; Chrome fixture automatic/manual callback and operational logging checks passed. See docs/VALIDATION.md. Real ChatGPT authorization and MCP acceptance pending.


Dev.33: real dev.32 OAuth consent, callback, PKCE and token issuance succeeded. Authenticated public MCP POST returned 502. Direct loopback port 2000 initialize returned 403 without bearer; YakIndex source requires local client bearer. Do not bypass that protection. Add native preflight and bridge/origin diagnostics. User must configure the existing local MCP client credential if missing.


Dev.34 cloud source candidate: native OAuth discovery/registration/callback/refresh, fail-closed native preflight and guided application access. Not built, tested, installed or deployed. Existing dev.33 remains active. Reconcile any interrupted local dev.34 edits before pulling; do not overwrite unrelated local changes. Static bearer apps with no discovery (including observed YakIndex 403 without challenge) still require a user-authorized connection key; no generic automatic extraction exists.

Dev.34 follow-up: user-selected local JSON configuration import, exact endpoint/port matching, pending authorization invalidated on disconnect/edit/delete, copy URL gated on native preflight and connected HTTPS tunnel. Added OAuth discovery/PKCE/refresh/replay/network policy fixture tests; execution pending.

Dev.34 cloud follow-up: native refresh failure is visible as reauthorization required; status polling uses the session dashboard path even on callback error; URL copy fails closed on unavailable status; unsuccessful imports clear the previous input and reject unresolved placeholders. Callback no-referrer and native credential clearing on account loss. Build pending.

## 0.1.0-dev.35 (2026-12-14)

Deployed f10980f on the Windows client and Linux development server. Disconnect clears stale prompts and check results. The dashboard distinguishes application sign-in, missing access and rejected credentials. Local discovery tries matching well-known metadata when an authentication challenge is absent. The disconnected authorization page identifies the requested application address and offers retry. See [verification and remaining limitations](docs/VALIDATION.md#dev35).

## 0.1.0-dev.36 (2026-12-14)

The local Windows client accepts one loopback HTTP MCP link. It reuses an unambiguous reservation or generates a name, requests access, launches compatible sign-in and keeps upstream credentials on the device. The running Linux server remains on dev.35 with the same protocol. See [validation](docs/VALIDATION.md#dev36).

## Owner deployment tooling (2026-12-23)

Local build, SSH deployment, history and rollback written for the existing server layout. No product code changed. First live deployment and owner acceptance are pending. See [validation](docs/VALIDATION.md#owner-deployment-tooling-2026-12-23).

## 0.1.0-dev.44 (2026-12-23)

Client-only: 30-minute parallel sign-in attempts with clear rejection reasons, tray version from VERSION, replacement of an older running client, and a menu item that copies the dashboard address. Owner acceptance pending. See [validation](docs/VALIDATION.md#dev44).
