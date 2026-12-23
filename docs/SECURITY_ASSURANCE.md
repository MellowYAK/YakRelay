# Security assurance and release gate

Scope: defensive review of owned YakRelay source and local isolated fixtures. No public-target exploitation, live credentials, or production changes.

## Trust boundary
The existing relay terminates TLS and can observe forwarded payloads. Local telemetry is not uploaded, but metadata may still reveal workload characteristics on the device. A compromised relay can originate protocol traffic for an already-open approved endpoint; the client cannot distinguish the true remote caller from the relay under the existing protocol. No end-to-end encryption or independent remote-caller authentication is claimed. The native grant is device-local, and the app's actual permission scope still matters. Do not connect a broad shell/filesystem/admin MCP grant to an untrusted relay. Use narrowly scoped application grants and isolated, non-administrator OS identities.

## dev.42 candidate
- Local form/pasted endpoint must match the freshly fetched project; within a signed-in session the same revision cannot change its destination. DPAPI-bound saved access remains bound to endpoint/revision. The local management port is never a forwarding or probing target.
- Local traffic read requires valid local session lifetime and same-origin browser context. Account reset discards monitor visibility. Retained worker entries and active connections can be bounded by the owner.
- Reverse HTTPS dial refuses non-HTTPS endpoints and redirects. Only allowed headers survive, with bounded values/counts. Device-owner operational quotas are configurable via the local dashboard, CLI and explicitly launched stdio MCP settings server. New optional quotas default to disabled to preserve existing throughput; recommended opt-in values are burst 40, 10/s, POST/DELETE 15 minutes, GET 60 minutes and 64 MiB response. The previous per-header value ceiling is retained as an editable default. Existing wire protocol ceilings are separate and still apply. Reconnect after changing settings. Authentication and exact local endpoint checks cannot be disabled by settings.
- No dependency on a model for access control. Tests use synthetic fixtures. Known dependency scanner is pinned and runs on CI; failure blocks release. Independent review must distinguish evidence from claims.

## dev.45 client updates
The tray asks GitHub for this repository's releases over HTTPS and sends no account, project or usage data; GitHub sees the device's IP address. The download must match the SHA-256 GitHub reports and the package checksum list, and it is installed only after a click. Packages are not signed: someone who controls the GitHub account could publish a harmful update that passes these checks. Signed release artifacts and verified update provenance (condition 4 below) remain open.

## dev.46 server usage line
After a grant is verified, the server writes one line per MCP request to its own service log: account, project, fixed AI client identity, HTTP and JSON-RPC method, tool name, byte counts, status and duration. Arguments, results, tokens, headers and addresses are not written. Method and tool names must match a short fixed character set; anything else becomes "other", so a caller cannot forge log lines. Tool names chosen by an application may still describe what a user does. Refused requests get no usage line. The log stays on the server under its normal journal retention.

## Open release conditions (all existing G0-G4 remain open)
1. Local device-owned per-tool permission policy and explicit user control, independently of server decisions; evaluate compatibility with standard MCP. Independent remote-caller identity and replay protection need a protocol design; standard clients cannot be claimed compatible until tested.
2. Cross-account, token audience, expiry/revocation, OAuth callback, redirect, SSRF, malformed messages, concurrency and resource-exhaustion negative fixtures; race and parser fuzzing; test Windows and Linux.
3. Independent security code review plus scoped external professional assessment against an isolated staging deployment; fix high/critical findings, retest and record proof.
4. Dependency vulnerability scan, secrets review, signed release artifacts, verified update provenance, SBOM, hardened deployment isolation, database/network least privilege, backups and incident-response/revocation procedures.
5. Explicit customer acceptance and production authorization. Never certify "no holes", or imply G0-G4 closed based on build/unit tests alone.

References: OWASP API Security Top 10 (https://api-security.owasp.org/), Go vulnerability management (https://go.dev/doc/security/vuln/), MCP authorization guidance (https://modelcontextprotocol.io/).
