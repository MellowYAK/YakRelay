# Linux development server: install, update, rollback

Development only. No public MCP relay or account database yet. Run as a dedicated non-root user. Prerequisites: Git, Bash, GNU coreutils, tar, flock, supported Go 1.26.12 on PATH (see go.mod and https://go.dev/dl/). Trust the official GitHub repository; main is a development branch, not a signed release.

```bash
git clone https://github.com/MellowYAK/YakRelay.git ~/YakRelay
cd ~/YakRelay
bash scripts/serverctl.sh install
~/.local/share/yakrelay/current/yakrelay-server version
```

Optional development systemd user service, default XDG paths only. Do not overwrite existing unit:

```bash
mkdir -p ~/.config/systemd/user
if [ ! -e ~/.config/systemd/user/yakrelay-dev.service ]; then
  install -m 600 deploy/systemd/yakrelay-dev.service ~/.config/systemd/user/yakrelay-dev.service
fi
systemctl --user daemon-reload
systemctl --user enable --now yakrelay-dev.service
curl --noproxy '*' http://127.0.0.1:18776/healthz
```

The service binds loopback only. Actual systemd restart/recovery tests pending. A user service may stop at logout unless the host admin enables linger. Do not expose it publicly. /readyz is intentionally 503.

After a push:

```bash
cd ~/YakRelay
bash scripts/serverctl.sh update
# Or restart an already-active development user service and check liveness:
bash scripts/serverctl.sh update --restart
# Show release pointers or revert:
bash scripts/serverctl.sh status
bash scripts/serverctl.sh rollback
```

Update fetches main, builds an exact commit snapshot, tests, checks hashes/version, then atomically switches current. No reset, clean or working tree build. Failed builds leave current unchanged. --restart requires systemctl, curl, python3 and attempts rollback on liveness failure. Without it, the running process is unchanged. To refresh the updater itself use git pull --ff-only in the clean source checkout. Non-fast-forward updates refused.

Persistent paths: ~/.config/yakrelay (configuration); ~/.local/state/yakrelay (future user/admin database and state). Code only: ~/.local/share/yakrelay/releases/COMMIT, current, previous. Update/rollback do not write configuration/state. First install creates missing directories only. Future PostgreSQL and identity storage must live outside releases. Database migrations, pre-migration backups, restore and backwards compatibility must be tested before production. Binary rollback is not database rollback. Maintain independent backups. No production signed releases or unattended upgrades yet.

Verification: Linux isolated fixture test passed install, update, no-op, broken build refusal, rollback and unchanged SHA256 of dummy admin configuration and user data. Not a live YakRelay database or systemd acceptance test.


## Headless operation (dev.3)
One binary; no separate headless build. The provided development unit runs start --headless. An existing unit using serve-dev remains compatible; update the unit explicitly if desired and reload systemd. No GUI dependencies.

```bash
bash scripts/serverctl.sh start
bash scripts/serverctl.sh stop
bash scripts/serverctl.sh restart
bash scripts/serverctl.sh logs
bash scripts/serverctl.sh health
bash scripts/serverctl.sh config
bash scripts/serverctl.sh connections
```

The connection registry command exits 3 until actual tunnel functionality exists. Config displays fixed development settings and persistent paths; it does not edit settings. The web UI flag refuses with an explicit error. Current service is loopback-only and /readyz returns 503. systemd lifecycle commands require the installed user unit; actual Linux systemd testing remains pending. Existing install/update/rollback separation of persistent config/state remains.
