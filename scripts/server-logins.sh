#!/usr/bin/env bash
# Read-only. Shows which step each recent client sign-in reached. Runs on the
# server as root, sent by Login-Status.ps1. Prints no passwords, tokens or codes.
set -euo pipefail
cd /
hours=${1:-24}; [[ $hours =~ ^[1-9][0-9]{0,2}$ ]] || { echo 'ERROR: hours must be 1-999'; exit 1; }
work=$(mktemp -d); trap 'rm -rf -- "$work"' EXIT
journalctl -u yakrelay-keycloak --since "$hours hours ago" --no-pager -o short-unix > "$work/identity" || true
journalctl -u yakrelay-management --since "$hours hours ago" --no-pager -o short-unix > "$work/management" || true
db(){ runuser -u postgres -- psql -At "$@"; }
db yakrelay_keycloak -c "select u.username||'|'||s.created_on||'|'||s.last_session_refresh||'|'||coalesce(s.data,'') from offline_user_session s join user_entity u on u.id=s.user_id join realm r on r.id=s.realm_id where r.name='yakrelay' and s.last_session_refresh > extract(epoch from now())-$hours*3600" > "$work/sessions"
db yakrelay_management -c 'select slug from yr_accounts' > "$work/accounts"
cp /etc/caddy/Caddyfile "$work/caddy"
python3 -I - "$work" "$hours" <<'PY'
import datetime, ipaddress, pathlib, re, sys
work = pathlib.Path(sys.argv[1])
read = lambda n: (work / n).read_text(errors="replace").splitlines()
clock = lambda t: datetime.datetime.fromtimestamp(float(t), datetime.timezone.utc).strftime("%m-%d %H:%M:%S")
name = lambda s: re.sub(r"[^A-Za-z0-9@._-]", "?", s)[:60]
events = []
errors = {"invalid_user_credentials": "wrong password", "user_not_found": "unknown user name",
          "user_disabled": "account disabled", "user_temporarily_disabled": "locked after repeated failures",
          "password_rejected": "new password does not meet the rules", "expired_code": "sign-in page expired"}
for line in read("identity"):
    t = line.split(" ", 1)[0]
    kind = re.search(r'type="([A-Z_]+)"', line)
    if kind and 'realmName="yakrelay"' in line:
        k = kind.group(1)
        if k == "UPDATE_PASSWORD_ERROR": continue  # Same event as UPDATE_CREDENTIAL_ERROR.
        user = re.search(r'username="([^"]*)"', line); err = re.search(r'error="([a-z_]+)"', line)
        err = err.group(1) if err else "unknown"
        step = {"LOGIN_ERROR": "1 password", "UPDATE_CREDENTIAL_ERROR": "1 password change", "CODE_TO_TOKEN_ERROR": "2 return to client"}.get(k)
        if step: events.append((float(t), name(user.group(1)) if user else "-", step, "STOPPED: " + errors.get(err, err)))
    elif "TokenEndpoint.full-scope-allowed" in line and "'yakrelay-desktop'" in line:
        events.append((float(t), "-", "2 return to client", "ok, sign-in or renewal accepted"))
results = {"ok": "ok, dashboard can open", "no_token": "STOPPED: request without a sign-in",
           "token_rejected": "STOPPED: sign-in not accepted by YakRelay", "account_not_provisioned": "STOPPED: user has no YakRelay account",
           "account_unavailable": "STOPPED: account database unavailable"}
reached = {}
for line in read("management"):
    t = line.split(" ", 1)[0]
    m = re.search(r"component=sign_in step=account result=([a-z_]+)(?: account=([a-z0-9-]+))?", line)
    if m:
        events.append((float(t), m.group(2) or "-", "3 YakRelay account", results.get(m.group(1), m.group(1))))
        if m.group(1) == "ok" and m.group(2): reached[m.group(2)] = float(t)
print(f"Sign-in steps, last {sys.argv[2]} hours (UTC)")
rows = []
for t, user, step, result in sorted(events):
    if rows and rows[-1][1:4] == [user, step, result]: rows[-1][4] += 1; rows[-1][5] = t
    else: rows.append([t, user, step, result, 1, t])
for t, user, step, result, count, last in rows[-40:]:
    more = f" ({count} times, last {clock(last)})" if count > 1 else ""
    print(f"{clock(t)}  {user:<20} {step:<20} {result}{more}")
if not events: print("No sign-in activity.")
# A network rule in Caddy answers before YakRelay sees the request, so derive it.
nets = None
for block in re.findall(r"@\w+\s*\{(.*?)\n\t\}", "\n".join(read("caddy")), re.S):
    if "/api/v1/me" in block:
        m = re.search(r"remote_ip\s+(.+)", block); nets = [ipaddress.ip_network(x, strict=False) for x in m.group(1).split()] if m else None
print("\nLatest accepted sign-in per user")
accounts = set(read("accounts")); latest = {}
for row in read("sessions"):
    user, _, seen, data = row.split("|", 3)
    if user not in latest or int(seen) > latest[user][0]: latest[user] = (int(seen), data)
for user, (seen, data) in sorted(latest.items(), key=lambda x: -x[1][0]):
    ip = re.search(r'"ipAddress":"([^"]+)"', data.replace("\\", ""))
    if user not in accounts: note = "no YakRelay account with this user name"
    elif nets is not None and ip and not any(ipaddress.ip_address(ip.group(1)) in n for n in nets): note = "STOPPED: this network is not on the server's allowed list"
    elif user in reached: note = "reached YakRelay at " + clock(reached[user])
    else: note = "no blocking rule found"
    print(f"{clock(seen)}  {name(user):<20} {note}")
if not latest: print("None.")
PY
