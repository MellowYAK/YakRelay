# Development HTTPS holding endpoint

Status: partial development infrastructure. The repository's [Caddyfile example](../deploy/caddy/Caddyfile.example) serves a fixed HTTP 503 message over HTTPS. It contains no reverse proxy, file server, application routes or backend address. YakRelay remains a separate non-root headless process listening only on `127.0.0.1:18776`. Public HTTPS does not expose YakRelay health, management or MCP access, and does not complete TLS-01, EDGE-01 or any full V3 acceptance gate.

## Configuration and dependency

Use the official Caddy systemd service under its dedicated `caddy` account, distinct from `yakrelay`. Review and preserve any existing web services and configuration before installing or merging this site. Install the package through the [official signed APT repository](https://caddyserver.com/docs/install#debian-ubuntu-raspbian), keeping signature verification enabled. The selected deployment dependency is Caddy 2.11.9, with Debian amd64 package SHA-256 `bbea4aeaadc86b233c168cc33bad9daa1cbce756dc08949b783b45398f8e65cb`; this selection alone is not evidence of a completed installation or live HTTPS acceptance.

The template uses `relay.example.com`. Replace that example only in the host's `/etc/caddy/Caddyfile`, after reviewing any existing configuration. Keep the deployed hostname configuration, certificate private keys, ACME account keys and runtime state outside Git. Preserve YakRelay's existing installer and user service. The verified package metadata is recorded in [the dependency lock](../build/locks/caddy-linux-amd64.json).

The template explicitly configures one ACME issuer, `https://acme-v02.api.letsencrypt.org/directory`, and disables TLS-ALPN challenges, leaving HTTP-01 enabled. Caddy's normal automatic HTTPS handles HTTP redirects, certificate issuance and renewal. Correct public A/AAAA records, reachable TCP 80/443 and persistent writable certificate storage are required. Keep TCP 80 available for HTTP-01 renewals. [Caddy TLS issuer configuration](https://caddyserver.com/docs/caddyfile/directives/tls), [automatic HTTPS](https://caddyserver.com/docs/automatic-https).

Listeners are public TCP 80 and 443 for HTTP/HTTPS, with the Caddy admin API restricted to `127.0.0.1:2019`. The template enables only HTTP/1.1 and HTTP/2, avoiding Caddy's HTTP/3 UDP listener. It adds `Cache-Control: no-store` and `X-Content-Type-Options: nosniff` to the static HTTPS response. Retain the normal TLS defaults. [Caddy server and admin options](https://caddyserver.com/docs/caddyfile/options).

## Service commands and persistent storage

These administrator commands inspect, format, validate and reload the host configuration. `fmt --diff` makes no changes and exits 1 when formatting differs; use `fmt --overwrite` only when intentionally formatting the reviewed file. Validate as the same non-root account that runs the service before applying configuration.

```bash
caddy version
sudo caddy fmt --diff /etc/caddy/Caddyfile
# Optional, after reviewing formatting differences:
sudo caddy fmt --overwrite /etc/caddy/Caddyfile
sudo runuser -u caddy -- env HOME=/var/lib/caddy \
  /usr/bin/caddy validate --config /etc/caddy/Caddyfile --adapter caddyfile
```

After successful validation, enable/start the service for an initial installation, or reload an already running service after a configuration change:

```bash
# Initial service activation:
sudo systemctl enable --now caddy
# Apply a reviewed change to an already running service:
sudo systemctl reload caddy
sudo systemctl status caddy --no-pager
sudo systemctl show caddy -p User -p MainPID -p ActiveState -p SubState
sudo journalctl -u caddy --no-pager -n 100
sudo ss -ltnup
```

The official service runs as `caddy` with home `/var/lib/caddy`. Its default persistent certificate, private key and ACME state directory is `/var/lib/caddy/.local/share/caddy`; its autosaved configuration directory is `/var/lib/caddy/.config/caddy`. The administrator-managed Caddyfile remains `/etc/caddy/Caddyfile`. Verify any service environment overrides before assuming these defaults. Keep the data directory private, persistent and writable by `caddy`; preserve it across package updates and reloads. [Official service and storage paths](https://caddyserver.com/docs/running#using-the-service), [data directory conventions](https://caddyserver.com/docs/conventions#data-directory).

The [service drop-in example](../deploy/caddy/yakrelay-edge.service.conf.example) adds restart on failure with a three-second delay and `NoNewPrivileges=true`. It clears the packaged ambient capabilities and grants only `CAP_NET_BIND_SERVICE`, also bounding the capability set to that permission. This static HTTP/1.1/HTTP/2 edge does not need the packaged `CAP_NET_ADMIN`. Install the reviewed example as `/etc/systemd/system/caddy.service.d/yakrelay-edge.conf`, run `systemctl daemon-reload`, verify the effective unit, then restart Caddy to apply service changes. Preserve existing overrides. This supplements the official service; it does not create a second server or certificate manager.

Caddy provides the TLS automation. No separate cron renewal, Certbot installation or second certificate manager is needed. Automatic renewal is configured when this managed site is running; an initial issuance or reload does not prove that a later scheduled renewal has occurred. Do not delete valid certificate state or repeatedly force issuance to simulate renewal. [Automatic HTTPS lifecycle](https://caddyserver.com/docs/automatic-https).

## Acceptance scope

Run these checks against the configured hostname, replacing `relay.example.com` locally. They are procedures; actual results belong in [validation evidence](VALIDATION.md).

```bash
curl --noproxy '*' --head http://relay.example.com/
curl --noproxy '*' --silent --show-error --dump-header - \
  https://relay.example.com/healthz
curl --noproxy '*' --silent --show-error --output /dev/null \
  --write-out 'HTTP=%{http_code} TLS_verify=%{ssl_verify_result}\n' \
  https://relay.example.com/
curl --noproxy '*' --silent --show-error \
  http://127.0.0.1:18776/healthz
```

- HTTP redirects to the same hostname over HTTPS. An arbitrary inactive ACME challenge path may redirect; successful HTTP-01 issuance must be confirmed from Caddy's actual issuance logs.
- HTTPS validates the hostname and trusted certificate chain without disabling certificate verification. Record issuer, SAN, validity dates and certificate fingerprint in the appropriate deployment evidence.
- Public `/`, `/healthz`, `/readyz`, `/mcp` and POST requests receive the fixed 503 holding response, with no YakRelay JSON or application data. This public 503 is static and does not report backend readiness.
- Local YakRelay `/healthz` remains 200 and `/readyz` remains the expected 503. Socket inspection shows YakRelay only at `127.0.0.1:18776`, Caddy's admin endpoint only at `127.0.0.1:2019`, and no HTTP/3 UDP listener. External probes cannot reach the backend or admin ports.
- Caddy runs as its dedicated user and is enabled under systemd. A graceful reload preserves HTTPS availability and persistent certificate state. Record renewal as configured unless an actual later renewal has been observed.

This holding endpoint does not implement FRP, tenant routing, endpoint authentication, authorization or a public MCP relay. Keep the existing development exposure boundary until those separate security gates pass.
