# Deploying and rolling back the server

Deployment runs from a Windows computer directly to the server over SSH.

## One-time setup

1. Create `deploy\server.local.json` from `deploy\server.example.json` and fill in the server address and its public ed25519 host key. Git ignores this file.
2. Run `scripts\Setup-Server-Access.cmd` and enter the server password. It creates an SSH key on this computer and authorizes it on the server.

Without this setup deployment still works, but asks for the server password twice each time.

## Actions

| Goal | Command |
|---|---|
| Deploy the code in this folder | `Deploy-Server.cmd`, then `Y` |
| Return to the previous version | `Rollback-Server.cmd`, then `Y` |
| Show what the server runs | `.\Deploy-Server.cmd -Status` |
| Return to a specific version | `.\Rollback-Server.cmd -Release <release>`, with an ID from the server history |

Changes that are not on GitHub are included and marked `local` in the build ID. Running the rollback again returns to the version you left.

## What a deployment does

1. Runs the tests and builds the Linux binary from the local folder.
2. Uploads over SCP only to a server whose host key matches, then checks SHA-256 on the server.
3. Stores the new version in its own directory. Earlier versions are never deleted.
4. Switches the active YakRelay services to the new version and restarts them. MCP connections drop briefly.
5. Restores the previous version automatically if a service is unhealthy.

An identical binary restarts nothing. Keycloak, Caddy, PostgreSQL, certificates, configuration and accounts are not changed. A rollback restores the binary, not the database.

## History and logs

- Local: `.deploy\history.jsonl` and `.deploy\logs\`, ignored by Git.
- Server: `/var/lib/yakrelay-deploy/history.jsonl`, readable by root only.

## Problems

| Message | What to do |
|---|---|
| `Host key verification failed` | Stop. The server key changed; find out why before continuing. |
| `The previous version was restored` | The server is back on the previous version. The log has the reason. |
| `automatic recovery also failed` | Check on the server: `journalctl -u yakrelay-management -n 50` |
| `The connection was lost` | The server finishes or reverts by itself. Check with `-Status`. |
| `another deployment is running` | Wait for it to finish, then try again. |

After this kind of deployment `serverctl.sh update` refuses to run, because the active version is not a GitHub commit. `serverctl.sh status` and `rollback` still work.
