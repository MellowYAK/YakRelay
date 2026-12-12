# Progress — 0.1.0-dev.3 (2026-12-12)
P0 bootstrap: client CLI, separate loopback-only development server, version, public docs, component map. Windows unit tests and both OS builds passed; details in docs/VALIDATION.md. Go toolchain pinned; full G0 dependency inventory/SBOM open.
G1 FRP isolated data-plane proof: NOT_RUN.
G2 managed MCP and real client compatibility: NOT_RUN.
G3 native OAuth, SSE/STDIO, installation, restore, and UI: NOT_RUN.
G4 hosted service: NOT_RUN; NO_GO.
Next: dependency lock and isolated two-tenant FRP admission proof. No existing product or production service migration.

OPS-02 partial: Linux source install/update/rollback, separate state/config paths and fixture-tested preservation. Actual systemd, database backup/migration and production installer remain NOT_RUN.

Headless process and CLI lifecycle commands implemented; UI and data-plane connections remain NOT_STARTED. Actual Linux systemd lifecycle and VPS install NOT_RUN; local live headless HTTP checks passed.
