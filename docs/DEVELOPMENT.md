# Development

Build one component at a time: map -> reuse decision -> implement -> integrate -> focused real test -> clean -> record evidence/version -> close. Do not start a competing implementation of the same responsibility. Use Git as source of truth. Keep component IDs stable, list files/symbols/dependencies and evidence in the registry. Track DEVELOPMENT_COMPLETE independently from CUSTOMER_ACCEPTED. No live infrastructure changes in development without explicit authorization.

Go module: standard library only in bootstrap; Go 1.26.12 selected, official download/checksums at https://go.dev/dl/. For Windows use a verified portable archive if desired, outside tracked source (.tools). Never commit downloaded tools, credentials, runtime config or binaries. Run gofmt, go vet and go test before committing. Future build locks must cover FRP/Caddy/Keycloak/PostgreSQL/adapter images and binaries.
