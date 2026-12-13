# Private MCP pilot

YakRelay is independent of the applications that host MCP servers. For a private test use any compatible local MCP server that you control, with a dedicated test credential and explicitly approved access scope.

Example reservation (illustrative only):

- Relay: https://relay.example.com
- Account: alice
- Project: examplemcp
- Origin: http://127.0.0.1:8000/mcp
- Reserved URL: https://relay.example.com/alice/examplemcp/mcp

Use the existing central management and connection lifecycle workflow. A reservation is not a live public connection. Verify native authentication, TLS pinning, ownership, allowed tools, transport and OAuth before publication. Do not reuse credentials or broaden permissions.

The historical application-specific integration fixture and detailed original local pilot notes have been archived outside the source checkout. They are not product dependencies or required installation steps. Generic regression tests are in internal/pilot, internal/mcpedge and internal/management.

See CONNECTION_LIFECYCLE.md and PROJECT_MANAGEMENT.md for supported procedures.
