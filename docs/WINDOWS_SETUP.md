# Windows setup and restricted OpenSSH pilot — dev.11

Use the prebuilt Windows package on the target machine; Go and C# compilers are required only by developers building the package.

## Setup
Extract the complete package and open Install-YakRelay.cmd. The installer checks package SHA-256 values, installs the dashboard per-user, and checks the official Microsoft-signed OpenSSH Client and ssh-keygen. If missing, it asks whether to install the Windows optional client feature using normal UAC. No server feature, third-party download, antivirus or execution-policy change. Declining or an unavailable feature leaves the dashboard installed but SSH pilot unavailable. A signature failure requires review. The prerequisite can also be checked independently with prepare-windows-openssh.ps1.

The package is unsigned as a whole; verify provenance and obey normal Windows policies. A signed consumer installer and a clean-machine missing-feature test remain required. There is no automatic FRP fallback or launch of the blocked binary.

## Restricted pilot
This candidate alternative uses Windows OpenSSH with a dedicated device identity and a pinned known_hosts file obtained from the authenticated VPS administrator. start-ssh-pilot.ps1 accepts one approved adapter/relay port pair. It uses no shell, agent, default SSH configuration, password or dynamic forwarding. It runs in the foreground; managed reconnect, enrollment and GUI control remain unimplemented. -CheckConfig checks effective options without a network connection. Invoke without -CheckConfig only after the VPS owner provisions the dedicated identity and confirms forwarding is permitted.

This is a separate legitimate transport design, not a mechanism to restore or modify blocked FRP artifacts. Do not activate if organizational policy prohibits forwarding. FRP's PUA classification remains unresolved.

Server acceptance requires a dedicated non-root SSH account with exact loopback port restriction (PermitListen, AllowTcpForwarding remote, GatewayPorts no, MaxSessions 0, key-specific restriction, no agent/X11/TTY/tunnel). Reuse the existing OAuth owner/resource gateway and pinned TLS adapter; native MCP credentials stay local. Preserve existing SSH services and public MCP 503 until the approved read-only MCP round trip and denial tests pass. See MANAGED_MCP_PILOT.md for the MCP authorization boundary.

Official Windows feature setup: https://learn.microsoft.com/en-us/windows-server/administration/openssh/openssh_install_firstuse
OpenSSH server policy: https://man.openbsd.org/sshd_config.5

Operational checkpoint: the restricted server Match additionally sets AllowStreamLocalForwarding no and PermitOpen none. Actual foreground SSH MCP succeeded; hidden/captured subprocess behavior and GUI lifecycle still need implementation/acceptance. See latest VALIDATION evidence.
