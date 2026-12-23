<div align="center">

# YakRelay

**Your local MCP servers. One client. Stable URLs.**

Self-hosted connectivity for Model Context Protocol servers, built for developers who want to keep their tools on their own machines.

[Getting started](#getting-started) · [Architecture](#how-it-works) · [Windows client](docs/WINDOWS_CLIENT.md) · [Server deployment](docs/DEPLOYMENT.md#deploying-to-the-existing-server) · [Roadmap](#development-status)

**Development preview · 0.1.0-dev.34 · Apache-2.0**

</div>

---

## What is YakRelay?

An MCP server may run perfectly on your computer, yet an AI client in the cloud cannot reach its loopback address. YakRelay is designed to bridge that gap without requiring a custom relay implementation inside every application.

Install one client on your machine, connect it to your own relay server, and reserve a separate address for each compatible MCP project. The server manages accounts and project addresses; the local client controls which origins are approved.

| You provide | YakRelay reserves |
| --- | --- |
| Project name: My MCP project | Project slug: examplemcp |
| Local MCP: `http://127.0.0.1:8000/mcp` | `https://relay.example.com/alice/examplemcp/mcp` |

The example is an address reservation, **not a live endpoint** in the current preview. The public relay transport and authorization must pass acceptance before publication.

## Why YakRelay?

- **One client, many projects.** A separate address for each project, with a single local management application.
- **Self-hosted by design.** Run the Linux server on your own VPS, with headless operation by default.
- **Local control.** Explicit loopback origins and native MCP authentication, without exposing the whole local network.
- **Predictable updates.** Versioned server releases, persistent configuration and state directories, rollback support.
- **Windows-friendly.** Desktop shortcut, notification-area icon and browser-based local management.
- **Standards-first.** Streamable HTTP, upstream FRP transport, and central OIDC authentication; no per-app relay SDK required for compatible origins.

## How it works

```mermaid
flowchart LR
    AI["Remote MCP client"] --> EDGE["HTTPS relay / VPS"]
    EDGE --> FRP["FRP transport"]
    FRP --> AGENT["YakRelay Client"]
    AGENT --> A["independent MCP server MCP"]
    AGENT --> B["Other MCP project"]
    UI["Local browser + tray"] --> AGENT
    UI --> ACCOUNT["Central OIDC / management API"]
    ACCOUNT --> DB["PostgreSQL"]
```

This diagram shows the intended product architecture. In dev.8, the local UI, project reservation API, TLS-pinned adapter and loopback pilot are implemented; public FRP routing is not accepted. The central management API requires separately configured PostgreSQL and Keycloak.

## Getting started

### Windows client

Clone the repository on Windows x64 with Go 1.26.12 and .NET Framework 4.x available.

```powershell
git clone https://github.com/MellowYAK/YakRelay.git
cd YakRelay
.\scripts\build-client-windows.ps1
.\scripts\install-client-windows.ps1 -PackageDir .\dist\windows-client-0.1.0-dev.13 -Launch
```

The installer verifies the local package hashes, installs a versioned per-user release and creates **YakRelay** on the desktop. Open the notification-area icon to return to the local dashboard; right-click for About / release history or stop the client and exit. About displays the installed version, installation time and bundled changelog.

The dashboard can initiate central OIDC login and reserve project URLs when the matching server API and identity provider are configured. Access credentials are session-only in this preview; persistent sign-in and automatic tunnel provisioning are not complete.

[Windows installation and limitations](docs/WINDOWS_CLIENT.md)

### Linux relay server

Use a dedicated non-root account, Linux, Git, Bash and the pinned Go toolchain.

```bash
git clone https://github.com/MellowYAK/YakRelay.git
cd YakRelay
bash scripts/serverctl.sh install
```

Follow the [Linux deployment guide](docs/LINUX_SERVER_UPDATE.md) for the user systemd unit. The default server is loopback-only and headless. Keep public ingress disabled until the applicable security gates pass.

To update an existing installation:

```bash
git pull --ff-only
bash scripts/serverctl.sh update --restart
```

For development of central accounts, see [central management](docs/CENTRAL_MANAGEMENT.md). The existing private MCP pilot is documented in [private MCP pilot](docs/PRIVATE_MCP_PILOT.md).

## Development status

| Capability | Current evidence |
| --- | --- |
| Linux headless installation, updates, rollback | Verified on development VPS |
| Windows desktop shortcut, tray process, local dashboard | Installed and process/HTTP smoke-tested |
| Central OIDC client and project API | Implemented; isolated/mock tests |
| PostgreSQL persistence | Implementation present; live DB tests pending |
| Multiple account-scoped project reservations | API isolation tests passed |
| Local MCP adapter and native bearer checks | Independent MCP SDK integration verified in a private pilot |
| FRP transport through VPS | Not verified; WSS failure under investigation |
| Public MCP HTTPS endpoints and ChatGPT connection | Not available |
| Automatic device enrollment / reconnect / revocation | Planned |
| Persistent login and production installers | Planned |

YakRelay is **not production-ready**. Do not publish an unauthenticated MCP origin or expose the development FRP listener.

## Security and project principles

The relay must never grant arbitrary remote access to the local network. Native MCP authentication remains authoritative for compatible origins. Local origins are explicitly approved. The production design separates device enrollment, account authorization and MCP authorization; TLS termination is not end-to-end encryption.

See [SECURITY.md](SECURITY.md), [architecture](docs/ARCHITECTURE.md), [component registry](docs/COMPONENT_REGISTRY.json), and [validation evidence](docs/VALIDATION.md).

## Contributing

Start with [AGENTS.md](AGENTS.md) and [development instructions](docs/DEVELOPMENT.md). Changes should include tests and truthful evidence. The next priority is isolated FRP admission and live central authentication/database acceptance, not public exposure.

## License

Apache License 2.0. See [LICENSE](LICENSE).


## Managed MCP pilot
Dev.8 implements the private OAuth resource gateway and single-device FRP admission proof. See [managed MCP pilot](docs/MANAGED_MCP_PILOT.md) for deployment and strict acceptance boundaries. Public routing is not verified.

Current deployment checkpoint: dev.12 installed; live migration, isolated authenticated project CRUD and EXAMPLE USER-signed-in Windows dashboard CRUD verified. Public MCP remains unavailable. Independently restricted OpenSSH carried real private MCP calls and manual reconnect; automatic lifecycle and MCP OAuth/ChatGPT acceptance remain open. FRP remains blocked and antivirus protection unchanged.


Windows FRP transport is blocked by the active FRProxy classification on the pilot machine. See [Windows transport security review](docs/WINDOWS_TRANSPORT_SECURITY.md). The management client remains independent; do not disable antivirus.


For a prebuilt Windows package, use Install-YakRelay.cmd. The optional official Windows OpenSSH Client feature can be installed during setup with consent. See [Windows setup](docs/WINDOWS_SETUP.md). This is a private pilot, not an available public transport or a published signed installer.

Latest SSH checkpoint: actual independent MCP server MCP initialize/tools-list/project-status crossed restricted Windows OpenSSH after updating only the8767 read origin to installed independent MCP server0.1.0a8. OAuth gateway/public MCP, GUI enrollment/lifecycle and clean-machine acceptance remain incomplete.


Project reservations now support editing the name, URL name and local target, and confirmed deletion. See [project management and migration](docs/PROJECT_MANAGEMENT.md). Existing reservations are preserved; publication still requires a verified connection.


Dev.13 introduces real connection controls and server-verified private status, for an explicitly enrolled single pilot. See [connection lifecycle](docs/CONNECTION_LIFECYCLE.md). Public MCP and automatic enrollment remain pending.

Dev.14 checkpoint: actual operator-approved8766 private MCP and owned dashboard connection lifecycle, including automatic retry after SSH interruption, verified. Compiled preflight validates owner/SYSTEM ACL and official catalog/Authenticode signature without runtime scripts or policy overrides. Public MCP OAuth and ChatGPT acceptance remain pending; a private TLS connection is not a public endpoint.

Dev.15 adds dedicated resource-client introspection for Keycloak's enforced audience checks. Real isolated OAuth resource binding passed; full owner gateway and ChatGPT round trip remain pending.

The approved8766 write origin uses yakrelay.mcp.write for MCP OAuth. Public exposure is still gated on end-to-end authorization tests.


Dev.26 adds opt-in self-service private HTTPS tunnels without SSH provisioning. The public OAuth gateway is still a separate deployment feature; arbitrary reservations are not yet automatically public. See docs/CONNECTION_LIFECYCLE.md.


Dev.27 introduces a resource-bound OAuth broker for owner-connected HTTPS tunnels. Dev.43 adds a fixed Claude OAuth client alongside ChatGPT, with distinct verified callbacks and secret-free registration diagnostics. See docs/PUBLIC_OAUTH.md for exact deployment and scope.


Dev.28: consent HTML uses same-origin referrer policy; callback and all other OAuth responses retain no-referrer. Regression checks verify valid same-origin consent and reject null or untrusted Origin.

Dev.29 separates the identity callback from a fresh browser-bound consent document and shows reconnect guidance on expired or rejected consent. Full live ChatGPT acceptance remains pending.
