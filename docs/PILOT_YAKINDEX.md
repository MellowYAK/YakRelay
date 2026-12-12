# YakIndex first private pilot (0.1.0-dev.4)

Status: loopback-only development, not publicly deployable. Real YakIndex MCP SDK round trip through the YakRelay edge and pinned TLS adapter passed on Windows against synthetic roots. FRP server config syntax verified with v0.72.0; FRP client execution was denied on Windows, so FRP/WSS end-to-end, public HTTPS MCP and ChatGPT/OAuth are NOT_RUN. Keep Caddy's existing 503 public response and do not expose any FRP listener. Do not merge the separate HTTPS PR as part of this release.

## First owner / route

- Display name: MIKE, slug: mike
- Project: YakIndex, slug: yakindex
- Proposed canonical pilot path: /mike/yakindex/mcp
- Planned public URL: https://relay.mellowyak.com/mike/yakindex/mcp (not active).
- Example device slug: desktop (operator chooses actual device).
- Local MCP: http://127.0.0.1:8766/mcp if confirmed available; existing YakIndex HTTP is bearer-authenticated, scoped to explicitly approved roots and role. Preserve Host, origin checks and bearer authentication. Use read role and a fresh dedicated random 32+ character token; no live owner database in tests.

The dev.4 JSON registry supports a list of user records and multiple unique project/device/private port bindings. It is not a password login, enrollment, shared user database, or authoritative multi-tenant security boundary. Init creates one user record without overwriting an existing registry. No auto-publication. The registry is explicitly loaded on server startup; changes require controlled restart. No remote client may mutate it. The native bearer is forwarded only to the configured same local origin, after verifying the unique adapter certificate pin. The native bearer has the same effective local permissions as the dedicated origin instance. Do not use a broad owner token.

## Local commands

Use existing deployment / update workflow under the non-root yakrelay account. First update source and binary using the current serverctl script. Preserve current persistent directories. The default headless unit still starts the ordinary liveness-only process; pilot is explicitly opted in for a local test, never automatically activated by an update.

Server binary (current release):
```sh
yakrelay-server pilot init /home/yakrelay/.config/yakrelay/pilot.json MIKE
yakrelay-server pilot list /home/yakrelay/.config/yakrelay/pilot.json
```

Run init only if the registry is absent; an existing registry must be preserved. Transfer only the route bearer SHA256 and adapter leaf certificate SHA256 via the authorized private operator channel. Add the actual approved route with two digest lines on stdin, native token digest first, adapter certificate digest second:
```sh
yakrelay-server pilot add /home/yakrelay/.config/yakrelay/pilot.json mike yakindex desktop http://127.0.0.1:8766/mcp 20001 < /private/path/approved-digests
```
Use the current binary's absolute path if it is not on PATH. Never put actual tokens or private keys into arguments, Git, logs or reports. Digests and private config are outside source control. Choose unused private ports after inspection.

Client commands (Windows executable or Linux build):
```sh
yakrelay pilot cert <new-private-directory>
yakrelay pilot adapter 127.0.0.1:18001 http://127.0.0.1:8766/mcp <token-digest-file> <adapter.crt> <adapter.key>
yakrelay pilot frp-config <approved-client-json>
```
The cert command prints only the SHA256 pin. Restrict key directory permissions/Windows ACLs; adapter certificates expire after 90 days. Only the local adapter may reach the approved origin; do not map arbitrary ports or LAN targets. Separate FRP pilot token from the native MCP bearer. The client JSON schema is in internal/pilot/frp.go: schema=1, host, port, token_file (absolute path), optional ca_file (absolute path), proxies array of user, project, adapter_port, relay_port. It supports multiple approved proxies in one FRP client configuration. Server CLI generates private frps config from registry:
```sh
yakrelay-server pilot frp-config <registry-path> <absolute-frp-token-file> 18777
```
Redirect output to a private config file; use upstream frps verify and frpc verify before running. JSON generation alone does not prove connectivity. Server and proxy listeners must remain 127.0.0.1. Shared token is ONLY for a trusted, isolated proof and is not per-device admission. Do not publish it through Caddy. For isolated WSS proof configure a separately trusted test TLS certificate and ensure hostname verification, review actual upstream WSS TLS behavior. Never disable certificate verification.

For isolated pilot edge, start an additional temporary loopback process on an unused port with start --headless --listen 127.0.0.1:18778 --pilot-config <registry-path>. Do not replace the existing systemd unit until actual runtime and rollback tests pass. Existing health reports overall relay_ready=false and connections_supported=false deliberately. Route list is configuration, not live connections.

## Test / acceptance

Run go vet ./... and go test -count=1 ./... on both platforms. With installed YakIndex 0.1.0a6 Python environment:
```sh
python tests/yakindex-pilot-fixture.py --client <client-binary> --server <server-binary>
```
This test runs a new temporary database and two synthetic roots; actual initialize, list_tools, read-only project_status, wrong root, missing/wrong bearer and unknown route tests. It bypasses FRP intentionally. Verify current pinned FRP archive against build/locks/frp.json. Obtain Linux FRP only from official upstream, verify both binaries/configs, run isolated proof with two different routes and no public listener. Stop owned fixture processes and remove only fixture data after test. If frpc is blocked by security policy, stop; do not bypass.

Before public release: per-device authenticated FRP admission hooks, no arbitrary proxy registration, TLS trust, revocation, session isolation, managed OAuth, actual two-device/multi-project end-to-end, external client and public HTTPS acceptance. Do not forward a shared token listener through public Caddy. Public 503 remains intentional. All full V3 gates open.
