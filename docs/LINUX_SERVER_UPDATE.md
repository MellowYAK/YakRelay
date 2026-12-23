# Linux development server: install, update, rollback

For routine deployment from the owner's Windows computer, see [DEPLOYMENT.md](DEPLOYMENT.md#deploying-to-the-existing-server). This page covers first installation and on-server updates from GitHub.

Development only. No public MCP relay or account database yet. Run as a dedicated non-root user. Prerequisites: Git, Bash, GNU coreutils, tar, flock, supported Go 1.26.12 on PATH (see go.mod and https://go.dev/dl/). Trust the official GitHub repository; main is a development branch, not a signed release.

## Dedicated service account and administrator access

Run this host setup as root. Inspect an existing `yakrelay` account and its home before using it; do not recreate it, change its UID, or overwrite its data. For a new account, use the ordinary UID range, a locked password and a nologin shell. The ordinary UID is intentional: with `SplitMode=uid`, journald creates private readable journals for ordinary users, while system UIDs write to the system journal. The account still exists solely to run YakRelay; do not grant sudo, `adm`, or `systemd-journal` membership. See [journald storage and user journals](https://www.freedesktop.org/software/systemd/man/255/journald.conf.html).

```bash
if ! getent passwd yakrelay >/dev/null; then
  useradd --create-home --user-group --home-dir /home/yakrelay \
    --shell "$(command -v nologin)" --comment 'YakRelay service account' yakrelay
  chmod 700 /home/yakrelay
fi
getent passwd yakrelay
id yakrelay
passwd --status yakrelay   # A newly created account must report L (locked).

loginctl enable-linger yakrelay
yakrelay_uid=$(id -u yakrelay)
systemctl start "user@${yakrelay_uid}.service"
```

User journals require persistent journald storage. Inspect the host's effective `Storage` and `SplitMode` settings and verify `logs` as `yakrelay`. If the host uses default `Storage=auto` and `/var/log/journal` is absent, root can enable persistence with `mkdir -p /var/log/journal`, `systemd-tmpfiles --create --prefix /var/log/journal`, and `journalctl --flush`. Preserve any existing logging policy; do not solve access by granting access to other services' journals.

For a locked nologin account, root can run the normal commands directly as that user; an interactive login is unnecessary. This shell helper sets the home, supported Go PATH, and user manager bus explicitly. It does not run Git, builds, or the application as root. Adjust the Go path if the verified toolchain is installed elsewhere.

```bash
yakrelay_uid=$(id -u yakrelay)
as_yakrelay() {
  runuser -u yakrelay -- env HOME=/home/yakrelay \
    PATH=/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin \
    XDG_CONFIG_HOME=/home/yakrelay/.config \
    XDG_DATA_HOME=/home/yakrelay/.local/share \
    XDG_STATE_HOME=/home/yakrelay/.local/state \
    XDG_RUNTIME_DIR="/run/user/${yakrelay_uid}" \
    DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/${yakrelay_uid}/bus" "$@"
}
as_yakrelay git clone https://github.com/MellowYAK/YakRelay.git /home/yakrelay/YakRelay
as_yakrelay bash /home/yakrelay/YakRelay/scripts/serverctl.sh install
```

If the repository is private, configure a repository-scoped read-only deploy key owned by `yakrelay`, with a GitHub SSH host key pinned from an independently trusted GitHub source and `StrictHostKeyChecking=yes`. Keep the private key outside the checkout, accessible only to `yakrelay`. Preserve `remote.origin.url` as the official HTTPS URL required by the installer. An exact repository-scoped Git `url.<SSH-URL>.insteadOf` rewrite can authenticate that one HTTPS URL over SSH for clone, fetch and update. Do not use a global rewrite for all GitHub URLs, put credentials in remote URLs, or commit SSH configuration or keys. Provision access locally; no key material belongs in this document.

## Install and enable the existing user service

The following commands run as the dedicated user, or via `as_yakrelay bash -c '...'` from root. Skip clone if the inspected checkout already exists.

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

The service binds loopback only. Linux VPS stop/start/restart, crash recovery and user journal access passed on 2026-12-12; see [validation evidence](VALIDATION.md). The linger setting above allows the enabled user service to start at boot and remain active without an interactive login. Actual host reboot has not been tested. Do not expose it publicly. /readyz is intentionally 503.

Root can install the same unit and operate the same CLI through the helper after installation:

```bash
as_yakrelay bash -c '
  mkdir -p ~/.config/systemd/user
  if [ ! -e ~/.config/systemd/user/yakrelay-dev.service ]; then
    install -m 600 ~/YakRelay/deploy/systemd/yakrelay-dev.service \
      ~/.config/systemd/user/yakrelay-dev.service
  fi
  systemctl --user daemon-reload
  systemctl --user enable --now yakrelay-dev.service
'
as_yakrelay systemctl --user status yakrelay-dev.service --no-pager
as_yakrelay bash /home/yakrelay/YakRelay/scripts/serverctl.sh health
as_yakrelay bash /home/yakrelay/YakRelay/scripts/serverctl.sh logs
as_yakrelay bash /home/yakrelay/YakRelay/scripts/serverctl.sh update --restart
as_yakrelay bash /home/yakrelay/YakRelay/scripts/serverctl.sh rollback --restart
```

The final two commands change the installed release and restart the service; run them when intentionally updating or rolling back. A rollback requires a distinct previous release. `serverctl.sh status` shows release pointers; use `systemctl --user status` for actual process state. For same-version commits, verify `current`/`previous` commit paths and the running PID's `/proc/PID/exe` as well as HTTP health. These setup examples are instructions, not evidence that a host's lifecycle or rollback tests have passed.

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

The connection registry command exits 3 until actual tunnel functionality exists. Config displays fixed development settings and persistent paths; it does not edit settings. The web UI flag refuses with an explicit error. Current service is loopback-only and /readyz returns 503. systemd lifecycle commands require the installed user unit; Linux VPS lifecycle and logs were tested on 2026-12-12. Existing install/update/rollback separation of persistent config/state remains.
