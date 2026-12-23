# Windows client — dev.7

Build on Windows x64 with the pinned Go 1.26.12 toolchain and .NET Framework C# compiler. No administrator elevation, no global service, no startup registry change. Build and install as the signed-in desktop user.

```powershell
.\scripts\build-client-windows.ps1 -GoExe <absolute-path-to-go.exe>
.\scripts\install-client-windows.ps1 -PackageDir .\dist\windows-client-0.1.0-dev.7 -Launch
```

The build produces yakrelay.exe, YakRelayTray.exe, install-client.ps1, VERSION and SHA256SUMS. The installer verifies the manifest, keeps releases under %LOCALAPPDATA%\YakRelayClient\releases\VERSION, and makes YakRelay.lnk on the actual user desktop. Existing unrelated shortcuts are not overwritten. This is a locally built, unsigned preview package; checksum verification is not publisher signature verification. No GitHub release binary is claimed.

Open the shortcut or click the notification-area icon. If hidden by Windows, use the overflow arrow. The tray starts a single local dashboard on 127.0.0.1:18779. A second launch signals the existing tray rather than spawning a second dashboard. Right-click "Stop client and exit" closes the owned local child through stdin, then stops the owned process if required. It never searches for or kills arbitrary other processes. Previously launched independent MCP server, FRP or pilot services are not adopted or stopped.

The dashboard uses a random local capability path and strict host/origin checks, and opens the default browser. Central login uses OIDC authorization code + PKCE with exact callback http://127.0.0.1:18779/oauth/callback. The server address is configurable; use your own relay hostname or the supplied YakRelay service default. Passwords are entered only on the identity provider page. Session tokens live in memory, not in local files; login can be required again after token expiry or restart. Dev.23 refreshes tokens in memory; persistent login across client restart is not implemented. The management API returns a server-owned reservation; all rows are pending transport, not active public URLs.

After closing the tray, an existing browser tab may remain open but the local dashboard no longer responds. To update a running client, stop it from its tray before installing/launching the new release. For full uninstall, close the tray, remove only its owned shortcut and dedicated YakRelayClient installation directory; do not remove independent MCP server or other pilot state.

The current preview has no automatically managed FRP or external origin children. The tray's stop action only stops services it actually owns. Actual visual click/menu and post-restart Windows acceptance remain pending; process/HTTP and owned-child shutdown have been verified.


## About and browser login
The dashboard header displays the installed version and links to About / release history. The tray has the same About menu entry. The installer records the first local installation time of each version in installed-at.txt, outside the package checksum manifest; re-running the same installer preserves the timestamp. About embeds CHANGELOG.md from the built source. This is the installed version, not a remote latest-release check. A portable build reports an unavailable installation time rather than guessing.
The dev.6 browser fix uses same-origin referrer policy for local forms, with a separate nonce-protected sign-in navigation page suppressing external referrers. Null/missing/foreign POST origins remain denied. The isolated Chrome fixture passed on dev.6 and dev.7 with a synthetic identity provider. Actual central sign-in remains pending.


Dev.8 builds a managed adapter CLI and mandatory-hook FRP config generator. See MANAGED_MCP_PILOT.md. Do not restart an existing signed-in desktop until the operator is ready; session is memory-only. This release does not yet automate tunnel enrollment or status.


Dev.9 includes check-windows-transport-security.ps1 and WINDOWS_TRANSPORT_SECURITY.md in the checksum-verified Windows package. Diagnostic is read-only and does not establish transport clearance.


Dev.12 adds Edit project and Delete project, editable display name, public URL slug and local MCP URL. Requires server dev.12 migration/API. See PROJECT_MANAGEMENT.md. Current status remains pending until transport/OAuth are verified.


Dev.13 adds real Connect, Disconnect, Reconnect, Test connection, Copy URL and lifecycle logs. Requires server dev.13 plus exact operator-approved device configuration. See CONNECTION_LIFECYCLE.md. No automatic enrollment, session refresh or public OAuth acceptance yet.

## Updates (dev.45)

An installed client checks this repository's GitHub Releases 30 seconds after start and every 6 hours. When a newer version exists, the tray shows a notification and an Install item. Installing asks once, verifies the download, runs the package's own installer, keeps the previous release directory and restarts the client. Connections stop during the restart and sign-in may be needed again. Turn checking off with Check for updates automatically in the tray menu. A copy that was not installed opens the Releases page instead. See SECURITY_ASSURANCE.md for what the checks do and do not prove.
