# YakRelay development baseline (dev.44)

Dev.44 source checkpoint: Git 47b9c9d. YakIndex was unavailable; see docs/VALIDATION.md#dev44.

Dev.43 source checkpoint: Git HEAD 19f619a before the OAuth edit. YakIndex MCP projects_list failed with an internal error and installed CLI could not read its database schema. The owner explicitly authorized a documented checkpoint exception on 2026-12-18. No YakIndex checkpoint, refresh or capability record is claimed. Public OAuth client changes are limited to fixed ChatGPT and Claude identities and callbacks; live deployment remains subject to the security gate.

Source baseline: 4b983d872799c978cad734c41d25d67adc35bc11. Windows dev.40 and Linux dev.35 are the last deployments reported in the 2026-12-14 handoff; recheck before deployment. This document is a development record, not a runtime dependency.

## Protected functional map

| Capability | Introduced/improved | Source and regression anchors | Evidence / invariant |
|---|---|---|---|
| Loopback origin validation | dev.1–4 | internal/origin/origin.go, origin_test.go | Explicit local target and port; no general proxy |
| Tray and browser lifecycle | dev.5–9 | desktop/windows/Tray.cs, scripts/install-client-windows.ps1 | Default browser, stop only owned processes |
| Account and endpoint registry | dev.10–14 | internal/management/db.go, db_edit.go, edit.go, internal/desktop/projects.go | Ownership, stable slug, revision invalidates old access |
| Protocol and public authorization | dev.15–35 | internal/mcpedge/edge.go, modern.go, internal/management/public_oauth_flow.go, public_oauth_tokens.go, public_oauth_test.go | Separate management, origin and public grants; preserve CSP-safe browser transition and fail closed |
| Dynamic outbound tunnel | dev.23–29 | internal/reverse/client.go, protocol.go, internal/management/reverse.go | Authenticate route ownership and revision; no mandatory app SDK |
| Consent and recovery | dev.30–35 | internal/management/public_oauth_flow.go, internal/desktop/local_probe.go | No duplicate submissions; preserve valid consent through transient disconnect; distinguish public OAuth from origin authorization |
| Single-link connection and native OAuth | dev.34–40 | internal/desktop/desktop.go, native_oauth.go, native_setup.go, local_probe.go, application_link_test.go, native_oauth_test.go | Discover from protocol; verify initialize before tunnel; separate tab, PKCE, state, no duplicate request, no app-specific assumptions |
| Manual Bearer and JSON import | dev.34–40 | internal/desktop/desktop.go, connection_actions.go, application_link_test.go | Explicit manual fallback; never send origin secret to public relay |
| Live status and copy readiness | dev.38 | internal/desktop/desktop.go, connection_actions.go | Copy only when origin and tunnel verified; do not imply remote consent |
| Start/Stop and protected credential storage | dev.39 | internal/desktop/saved.go, saved_windows.go, saved_windows_test.go, connection_actions_test.go | DPAPI, bind to account/target/revision, stopped restore, explicit forget; never plaintext |
| Pairing-code guard and expiry | dev.40 | internal/desktop/desktop.go, native_oauth.go, application_link_test.go | No pairing code as Bearer during approval; local 11-minute limit is not provider expiry |
| Client sign-in attempts | dev.44 | internal/desktop/desktop.go (startLogin, callback), login_test.go | One-time state and separate PKCE per tab, 30-minute limit matching the server, rejection never reveals the dashboard address |
| Consistent client version and replacement | dev.44 | desktop/windows/Tray.cs, scripts/build-client-windows.ps1 | Tray version generated from VERSION; replaces another running version only after confirmation |
| Owner deployment and rollback | dev.43 | Deploy-Server.ps1, Rollback-Server.ps1, scripts/server-release.sh, scripts/server-deploy-common.ps1, tests/server-release-fixture.sh | Pinned host key, checksums, single deployment at a time, automatic recovery; never touches data, configuration, Keycloak or Caddy |
| Owner Git window and command line | dev.44 | YakRelay-Git.cmd, YakRelay-Git-CLI.cmd, scripts/start-git-tool.ps1, desktop/windows/GitEngine.cs, GitText.cs, GitWindow.cs, GitCli.cs | Fixed repository and main only; never forces, never overwrites local changes; scans files and all outgoing commits; separate from server deployment and client build |
| Owner package build and release | dev.45 | scripts/package-client.ps1, desktop/windows/GitRelease.cs | Separate from Push; package tied to one saved commit; published only after GitHub checks and matching digests; a published version never changes |
| Client update from GitHub Releases | dev.45 | desktop/windows/Updater.cs, Tray.cs | Fixed repository, SHA-256 checked, install only after a click, earlier version kept; packages are not signed |
| Packaging and diagnostics | dev.32–40 | internal/diagnostic/, scripts/build-client-windows.ps1, scripts/install-client-windows.ps1, scripts/serverctl.sh, .github/workflows/validate.yml | Filter secrets, preserve installed releases, focused tests and rollback |

## Evidence and limits

Handoff reports Windows vet, tests in 11 packages, build/install/startup at dev.40; local native callback succeeded and origin verified before tunnel request. User reports successful Connect. A read-only MCP tool call returned a project list in the current conversation, but transport attribution to the specific YakRelay route was not independently established. Do not infer refresh, restart recovery or universal protocol support. Server production gates G0–G4 remain open. Preserve prior grants and addresses; never revoke to manufacture a fresh test.

## Proposed roadmap (not implemented or authorized by this list)

| Version | Objective |
|---|---|
| dev.41 | Separate external approval from manual keys; preserve existing fallback and tab |
| dev.42 | Per-connection truthful lifecycle state |
| dev.43 | Refresh and durable credential recovery |
| dev.44 | Multiple independent pending OAuth requests |
| dev.45 | Opt-in startup and bounded reconnect |
| dev.46 | Transactional edit/delete and credential isolation |
| dev.47 | Localization and keyboard accessibility |
| dev.48 | Authentication discovery and compatible provider choices |
| dev.49 | Generic API-key profiles and explicit import |
| dev.50 | MCP transport compatibility |
| dev.51 | Local HTTPS and explicit stdio |
| dev.52 | Tool-level policy and active revocation |
| dev.53 | Signed packages, SBOM and rollback |
| dev.54 | Self-host installation and Linux secure storage |
| dev.55 | Precise connection diagnosis |
| dev.56 | Capability changes before granting access |
| dev.57 | Scoped addresses for one application |
| dev.58 | User-approved device migration |
| dev.59 | Local pre-connection analysis |
| dev.60 | Optional team product |

The roadmap is provisional; update against HEAD and keep future features distinct from verified current capabilities. YakIndex is an external development tool only. No product dependency or special-case integration.

## Additional owner-requested development scope

Local-only live traffic monitor (dev.41): see LOCAL_TRAFFIC_MONITOR.md. The previously proposed dev.41 approval/manual-key separation remains pending; future labels are provisional.
