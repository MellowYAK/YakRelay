#!/usr/bin/env bash
# Runs on the Linux server as root, sent there by Deploy-Server.ps1 and
# Rollback-Server.ps1. It changes only the YakRelay binary release and restarts
# only YakRelay services that run that binary. It never touches Keycloak, Caddy,
# PostgreSQL, certificates, configuration files or data, and never migrates.
set -euo pipefail
umask 077
cd /
# A dropped SSH connection must not stop the switch halfway.
trap '' HUP PIPE
say(){ printf '%s\n' "$*" 2>/dev/null || true; }
fail(){ say "ERROR: $*"; exit 1; }

action=${1:-}
[[ $(uname -s) == Linux && $(id -u) == 0 ]] || fail 'must run as root on the Linux server'
account=yakrelay
home=$(getent passwd "$account" | cut -d: -f6); uid=$(id -u "$account")
[[ $home == /* && -d $home ]] || fail "account $account is missing"
root=$home/.local/share/yakrelay
[[ -d $root/releases && $(readlink -f -- "$root") == "$root" ]] || fail "release store not found: $root"
journal=/var/lib/yakrelay-deploy
# scope|unit|loopback probe|expected status without credentials
services=(
  'user|yakrelay-dev.service|http://127.0.0.1:18776/healthz|200'
  'system|yakrelay-management.service|http://127.0.0.1:18780/api/v1/me|401'
  'system|yakrelay-mcp-private.service|http://127.0.0.1:18782/.well-known/oauth-protected-resource|200'
)
release_re='^releases/[a-f0-9]{40}$'
version_re='^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$'
build_re='^[0-9]{8}T[0-9]{6}Z-[a-z0-9]+-(clean|local)-[a-f0-9]{8}$'

# The release store belongs to the service account, so work there as that account.
as_user(){
  runuser -u "$account" -- env -i HOME="$home" PATH=/usr/local/bin:/usr/bin:/bin \
    XDG_RUNTIME_DIR="/run/user/$uid" DBUS_SESSION_BUS_ADDRESS="unix:path=/run/user/$uid/bus" "$@"
}
ctl(){ local scope=$1; shift; if [[ $scope == user ]]; then as_user systemctl --user "$@"; else systemctl "$@"; fi; }
get_pointer(){
  local target
  [[ -L $root/$1 ]] || return 0
  target=$(readlink -- "$root/$1")
  [[ $target =~ $release_re && -d $root/$target && ! -L $root/$target ]] || fail "invalid $1 pointer"
  printf '%s' "$target"
}
set_pointer(){
  as_user bash -c 'set -e; t=$(mktemp -d -- "$1/.pointer.XXXXXX"); ln -s -- "$3" "$t/link"; mv -Tf -- "$t/link" "$1/$2"; rmdir -- "$t"' _ "$root" "$1" "$2"
}
verify_release(){
  as_user bash -c 'cd -- "$1" || exit 1
    for f in yakrelay-server VERSION SHA256SUMS; do [[ -f $f && ! -L $f ]] || exit 1; done
    sha256sum --check --status SHA256SUMS && [[ $(./yakrelay-server version) == "$(cat VERSION)" ]]' _ "$root/$1"
}
version_of(){
  local v; v=$(as_user cat -- "$root/$1/VERSION") || return 1
  [[ $v =~ $version_re ]] || return 1; printf '%s' "$v"
}
build_of(){
  local b; b=$(as_user cat -- "$root/$1/BUILD_ID" 2>/dev/null) || b=''
  if [[ $b =~ $build_re ]]; then printf '%s' "$b"; else printf 'commit-%s' "${1#releases/}"; fi
}
running_release(){ # Release that a unit's main process really executes.
  local pid exe; pid=$(ctl "$1" show -p MainPID --value "$2" 2>/dev/null) || return 1
  [[ $pid =~ ^[1-9][0-9]*$ ]] || return 1
  exe=$(readlink -- "/proc/$pid/exe") || return 1
  exe=${exe% (deleted)}; [[ $exe == "$root"/releases/*/yakrelay-server ]] || { printf 'outside:%s' "$exe"; return 0; }
  exe=${exe#"$root"/}; printf '%s' "${exe%/yakrelay-server}"
}
probe(){ [[ $(curl --noproxy '*' --silent --output /dev/null --max-time 3 --write-out '%{http_code}' "$1") == "$2" ]]; }
wait_service(){
  local scope=$1 unit=$2 url=$3 code=$4 target=$5 i
  for ((i=0;i<30;i++)); do
    if [[ $(running_release "$scope" "$unit") == "$target" ]] && probe "$url" "$code"; then return 0; fi
    sleep 1
  done
  return 1
}
affected=()
find_affected(){
  local row scope unit url code state running start
  for row in "${services[@]}"; do
    IFS='|' read -r scope unit url code <<< "$row"
    state=$(ctl "$scope" is-active "$unit" 2>/dev/null) || true
    if [[ $state != active ]]; then say "  $unit: ${state:-not found}, left as is"; continue; fi
    start=$(ctl "$scope" show -p ExecStart --value "$unit")
    running=$(running_release "$scope" "$unit") || fail "cannot inspect $unit"
    [[ $start == *"$root/current/yakrelay-server"* && $running =~ $release_re ]] || fail "$unit does not use $root/current; inspect it before deploying"
    affected+=("$row"); say "  $unit: running $(build_of "$running")"
  done
  ((${#affected[@]})) || fail 'no active YakRelay service found; nothing was changed'
}
restart_all(){
  local target=$1 row scope unit url code
  for row in "${affected[@]}"; do
    IFS='|' read -r scope unit url code <<< "$row"
    say "  restarting $unit"
    ctl "$scope" restart "$unit" || { say "  $unit did not restart"; return 1; }
    wait_service "$scope" "$unit" "$url" "$code" "$target" || { say "  $unit failed its health check"; return 1; }
  done
  sleep 3 # Catch a process that answers once and then crashes.
  for row in "${affected[@]}"; do
    IFS='|' read -r scope unit url code <<< "$row"
    [[ $(running_release "$scope" "$unit") == "$target" ]] && probe "$url" "$code" || { say "  $unit is not stable"; return 1; }
  done
}
unit_names(){ local row out=''; for row in "${affected[@]}"; do row=${row#*|}; out+="${out:+,}${row%%|*}"; done; printf '%s' "$out"; }

old=''; target=''; prev=''; switched=0
record(){
  local result=$1 line
  line=$(printf '{"time":"%s","action":"%s","result":"%s","build":"%s","version":"%s","release":"%s","previous_build":"%s","previous_version":"%s","previous_release":"%s","services":"%s"}' \
    "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$action" "$result" "$(build_of "$target")" "$(version_of "$target")" "${target#releases/}" \
    "$(build_of "$old")" "$(version_of "$old")" "${old#releases/}" "$(unit_names)")
  printf '%s\n' "$line" >> "$journal/history.jsonl" || say 'WARNING: server history could not be written'
  say "YAKRELAY_RESULT $line"
}
recover(){
  switched=0
  say 'Returning to the previous version...'
  if set_pointer current "$old" && restart_all "$old"; then record restored; say 'The previous version is running again.'
  else record recovery_failed; say 'CRITICAL: automatic recovery failed. The server needs attention.'; fi
}
on_exit(){ local rc=$?; trap - EXIT; if ((switched)); then recover || true; rc=1; fi; exit "$rc"; }
trap on_exit EXIT
trap 'exit 1' INT TERM

show_status(){
  local p t row scope unit url code state running health
  for p in current previous; do
    t=$(get_pointer "$p")
    if [[ -n $t ]]; then say "$p: $(version_of "$t") $(build_of "$t")"; else say "$p: none"; fi
  done
  for row in "${services[@]}"; do
    IFS='|' read -r scope unit url code <<< "$row"
    state=$(ctl "$scope" is-active "$unit" 2>/dev/null) || true
    running=$(running_release "$scope" "$unit") || running=''
    health=failed; if probe "$url" "$code"; then health=ok; fi
    if [[ $running =~ $release_re ]]; then running=$(build_of "$running"); fi
    say "$unit: ${state:-not found}, health $health, running ${running:-nothing}"
  done
  say 'Recent operations:'
  if [[ -f $journal/history.jsonl ]]; then tail -n 5 -- "$journal/history.jsonl" || true; else say '  none recorded'; fi
}

case "$action" in
  status) show_status; exit 0;;
  deploy) stage=${2:-}; [[ $stage == /root/.yakrelay-deploy.* && -d $stage ]] || fail 'invalid upload directory';;
  rollback) wanted=${2:-};;
  *) fail 'usage: server-release.sh deploy <upload-directory> | rollback [release] | status';;
esac
for tool in curl flock runuser sha256sum tar; do command -v "$tool" >/dev/null || fail "$tool is required on the server"; done
install -d -m 700 -o root -g root "$journal"
exec 8>"$journal/lock"; flock -n 8 || fail 'another deployment is running'
as_user touch -- "$root/.update.lock"
exec 9<"$root/.update.lock"; flock -n 9 || fail 'serverctl.sh is updating this server'
old=$(get_pointer current); [[ -n $old ]] || fail 'no installed version to preserve'
prev=$(get_pointer previous)
verify_release "$old" || fail 'the installed version failed its checksum; nothing was changed'
say 'Services:'; find_affected

if [[ $action == deploy ]]; then
  files=(yakrelay-server VERSION BUILD_ID BUILD.json SHA256SUMS)
  for f in "${files[@]}"; do [[ -f $stage/$f && ! -L $stage/$f ]] || fail "upload is missing $f"; done
  (cd -- "$stage" && sha256sum --check --status SHA256SUMS) || fail 'uploaded files failed their checksum'
  build=$(cat -- "$stage/BUILD_ID"); [[ $build =~ $build_re ]] || fail 'invalid build ID'
  [[ $(cat -- "$stage/VERSION") =~ $version_re ]] || fail 'invalid version'
  same=0
  if as_user cat -- "$root/$old/yakrelay-server" 2>/dev/null | cmp -s - "$stage/yakrelay-server"; then
    same=1
    for row in "${affected[@]}"; do IFS='|' read -r scope unit _ <<< "$row"; [[ $(running_release "$scope" "$unit") == "$old" ]] || same=0; done
  fi
  if ((same)); then target=$old; say 'The server already runs this exact binary. Nothing was restarted.'; record unchanged; exit 0; fi
  target=releases/$(printf '%s' "$build" | sha256sum | cut -c1-40)
  [[ ! -e $root/$target && ! -L $root/$target ]] || fail 'this build was already uploaded'
  (( $(df -Pk -- "$root" | awk 'NR==2{print $4}') > 204800 )) || fail 'less than 200 MB free on the server'
  chmod 755 "$stage/yakrelay-server"
  incoming=$(as_user mktemp -d -- "$root/.stage.XXXXXX")
  tar -C "$stage" -cf - "${files[@]}" | as_user tar -C "$incoming" --no-same-owner -xf -
  as_user mv -T -- "$incoming" "$root/$target"
  verify_release "$target" || fail 'the new version failed verification; the running version was not changed'
else
  if [[ -n $wanted ]]; then target=releases/$wanted; [[ $target =~ $release_re && -d $root/$target && ! -L $root/$target ]] || fail 'unknown release'
  else target=$prev; fi
  [[ -n $target && $target != "$old" ]] || fail 'there is no other version to return to'
  verify_release "$target" || fail 'the requested version failed its checksum; nothing was changed'
fi

say "Switching $(version_of "$old") -> $(version_of "$target")"
switched=1
if ! set_pointer current "$target" || ! restart_all "$target"; then recover; exit 1; fi
switched=0
set_pointer previous "$old" || say 'WARNING: the rollback pointer was not updated'
record success
say "Now running $(version_of "$target") ($(build_of "$target"))"
