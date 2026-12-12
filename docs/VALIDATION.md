# Validation — 2026-12-12, 0.1.0-dev.1
Actual Windows amd64 execution: Go 1.26.12 archive SHA-256 verified, gofmt and go vet exit 0, go test -count=1 ./... exit 0 in four packages (client, server, origin, buildinfo). Windows client and development server version commands returned 0.1.0-dev.1. Local origin and CLI unit tests passed. HTTP handler tests cover healthz 200, readyz 503 and absent MCP route 404; loopback listener validation passed. Linux amd64 cross-builds succeeded; Linux runtime NOT_RUN.
Local untracked build SHA-256:
- Windows client: 72d4969bb5a6007d3492f2de3de94683d398bf88785fd6b6925a81ccc1738228
- Windows dev server: 737713c5c8132f3485480547d17a6d2ce494ccfeae98b46decb923509b4a4eb99
- Linux server: 63c183da7ae8da58153b50f1a14ccd94c5e6ce51607b23691a126e7cf6453005
- Linux client: 05787cf9e9fee560b3330bb04e08495c1efb35a519858b9ce45e7ddbfd6e4099

NOT_RUN: FRP/WSS tunnel, identity enrollment, OAuth, real MCP calls, revocation, tenant isolation, streaming, live Linux, installers and public deployment. Docker engine was unavailable and not started. All product acceptance gates remain OPEN.
