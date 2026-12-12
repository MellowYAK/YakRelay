#!/usr/bin/env bash
# Development deployment only. Never run Git or builds as root.
set -euo pipefail
umask 077
fail(){ printf 'YakRelay: %s\n' "$*" >&2; exit 1; }
[[ $(id -u) != 0 ]] || fail 'run as the dedicated non-root YakRelay user'
[[ $(uname -s) == Linux ]] || fail 'Linux required'
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
root="${XDG_DATA_HOME:-$HOME/.local/share}/yakrelay"
config="${XDG_CONFIG_HOME:-$HOME/.config}/yakrelay"
state="${XDG_STATE_HOME:-$HOME/.local/state}/yakrelay"
unit=yakrelay-dev.service
health=http://127.0.0.1:18776/healthz
usage(){ echo 'Usage: serverctl.sh {install|update|rollback|status|start|stop|restart|logs|health|connections|config} [--restart]'; }
action=${1:-}; restart=0
[[ $# -ge 1 && $# -le 2 ]] || { usage; exit 2; }
if [[ $# == 2 ]]; then [[ $2 == --restart ]] || fail 'unknown option'; restart=1; fi
case "$action" in install|update|rollback|status|start|stop|restart|logs|health|connections|config) ;; *) usage; exit 2;; esac
[[ $action != status || $restart == 0 ]] || fail 'status cannot restart'
case "$action" in
  start|stop|restart|logs|health|connections|config)
    [[ $restart == 0 ]] || fail '--restart is only for update or rollback'
    [[ $root == "$HOME/.local/share/yakrelay" ]] || fail 'management commands require default release location'
    case "$action" in
      start|stop|restart)
        systemctl --user "$action" "$unit"
        ;;
      logs)
        journalctl --user-unit="$unit" --no-pager -n 100
        ;;
      health)
        curl --noproxy '*' --fail --silent --show-error --max-time 3 "$health"
        ;;
      connections)
        echo 'Connection registry not implemented; actual connections cannot be listed in this version.' >&2
        exit 3
        ;;
      config)
        printf 'ui_mode=headless\nlisten=127.0.0.1:18776\nconfig_directory=%s\nstate_directory=%s\n' "$config" "$state"
        echo 'Development configuration is fixed; account/settings management not implemented.'
        ;;
    esac
    exit 0
    ;;
esac
if [[ $action == status ]]; then
  printf 'code=%s\nconfig=%s\nstate=%s\n' "$root" "$config" "$state"
  for p in current previous; do printf '%s=%s\n' "$p" "$(readlink -- "$root/$p" 2>/dev/null || echo none)"; done
  exit 0
fi
mkdir -p -- "$root/releases"
exec 9>"$root/.update.lock"
flock -n 9 || fail 'another update is active'
stage=''
cleanup(){ [[ -z $stage ]] || rm -rf -- "$stage"; }
trap cleanup EXIT
# Pointer targets are always relative paths inside the code-only release store.
get_pointer(){
  local name=$1 target
  if [[ ! -e $root/$name && ! -L $root/$name ]]; then return 0; fi
  [[ -L $root/$name ]] || fail "$name is not a release symlink"
  target=$(readlink -- "$root/$name")
  [[ $target =~ ^releases/[a-f0-9]{40}$ && -d $root/$target && ! -L $root/$target ]] || fail "invalid $name pointer"
  printf '%s' "$target"
}
set_pointer(){
  local name=$1 target=$2 tmp
  tmp=$(mktemp -d -- "$root/.pointer.XXXXXX")
  ln -s -- "$target" "$tmp/link"
  if ! mv -Tf -- "$tmp/link" "$root/$name"; then rm -f -- "$tmp/link"; rmdir -- "$tmp"; return 1; fi
  rmdir -- "$tmp"
}
verify_release(){
  local dir=$1 v
  [[ -f $dir/VERSION && -x $dir/yakrelay-server && -f $dir/SHA256SUMS ]] || return 1
  (cd -- "$dir" && sha256sum --check --status SHA256SUMS) || return 1
  v=$(cat -- "$dir/VERSION")
  [[ $v =~ ^[0-9]+\.[0-9]+\.[0-9]+([.-][A-Za-z0-9.-]+)?$ ]] || return 1
  [[ $("$dir/yakrelay-server" version) == "$v" ]]
}
restart_and_check(){
  local expected=$1 body i
  systemctl --user restart "$unit" || return 1
  for ((i=0;i<20;i++)); do
    if body=$(curl --noproxy '*' --fail --silent --max-time 2 "$health") &&
       python3 -c 'import json,sys; d=json.load(sys.stdin); sys.exit(0 if d.get("version")==sys.argv[1] and d.get("mode")=="development" else 1)' "$expected" <<< "$body"; then return 0; fi
    sleep 1
  done
  return 1
}
old=$(get_pointer current)
prev=$(get_pointer previous)
if [[ $action == install ]]; then [[ -z $old ]] || fail 'already installed; use update'; fi
if [[ $action != install ]]; then [[ -n $old ]] || fail 'not installed; use install'; fi
if ((restart)); then
  [[ $action != install ]] || fail 'install first, then configure the user service'
  command -v systemctl >/dev/null && command -v curl >/dev/null && command -v python3 >/dev/null || fail 'restart requires systemctl, curl, python3'
  systemctl --user is-active --quiet "$unit" || fail 'development user service is not active'
  # Unit is only defined for default XDG locations; never restart an unrelated install.
  [[ $root == "$HOME/.local/share/yakrelay" ]] || fail 'restart requires default install location'
fi
if [[ $action == rollback ]]; then
  [[ -n $prev && $prev != "$old" ]] || fail 'no previous release'
  target=$prev
else
  [[ $(git -C "$repo" config --get remote.origin.url) =~ ^https://github\.com/MellowYAK/YakRelay(\.git)?$ ]] || fail 'unexpected origin; use the official checkout'
  command -v go >/dev/null || fail 'install the supported Go toolchain first'
  # Fetch only main. Do not merge, reset, clean, or build the working tree.
  git -C "$repo" fetch --no-tags origin refs/heads/main
  sha=$(git -C "$repo" rev-parse --verify 'FETCH_HEAD^{commit}')
  [[ $sha =~ ^[a-f0-9]{40}$ ]] || fail 'unexpected commit ID'
  if [[ -n $old ]]; then
    git -C "$repo" merge-base --is-ancestor "${old#releases/}" "$sha" || fail 'remote main is not a descendant of the current release; inspect history'
  fi
  target=releases/$sha
  if [[ -e $root/$target || -L $root/$target ]]; then
    [[ -d $root/$target && ! -L $root/$target ]] && verify_release "$root/$target" || fail 'existing release invalid; inspect manually'
  else
    stage=$(mktemp -d -- "$root/.stage.XXXXXX")
    mkdir -- "$stage/src" "$stage/release"
    git -C "$repo" archive "$sha" | tar -x -C "$stage/src"
    (cd -- "$stage/src"; export GOTOOLCHAIN=local CGO_ENABLED=0; go test -count=1 ./...; go build -trimpath -o "$stage/release/yakrelay-server" ./cmd/yakrelay-server)
    cp -- "$stage/src/VERSION" "$stage/release/VERSION"
    (cd -- "$stage/release"; sha256sum yakrelay-server VERSION > SHA256SUMS)
    verify_release "$stage/release" || fail 'candidate validation failed'
    mv -T -- "$stage/release" "$root/$target"
  fi
fi
verify_release "$root/$target" || fail 'target validation failed'
# Only first install creates state/config directories. Updates/rollback do not touch them.
if [[ $action == install ]]; then mkdir -p -- "$config" "$state"; fi
if [[ $target == "$old" ]]; then
  if ((restart)); then restart_and_check "$(cat -- "$root/$target/VERSION")" || fail 'current release restart/liveness failed'; fi
  echo "Already installed: $target"; exit 0
fi
if [[ -n $old ]]; then verify_release "$root/$old" || fail 'current release invalid; cannot ensure rollback'; fi
set_pointer current "$target"
if ((restart)); then
  if ! restart_and_check "$(cat -- "$root/$target/VERSION")"; then
    set_pointer current "$old" || fail 'CRITICAL: failed to restore current pointer'
    restart_and_check "$(cat -- "$root/$old/VERSION")" || fail 'CRITICAL: old pointer restored; service recovery failed'
    fail 'new liveness failed; previous release restored'
  fi
fi
if [[ -n $old ]]; then set_pointer previous "$old"; fi
printf 'Installed %s (%s)\n' "$(cat -- "$root/$target/VERSION")" "$target"
if ((!restart)); then echo 'Running process unchanged. Restart the development service explicitly if needed.'; fi
echo 'Development only: MCP relay readiness not verified. Config and state preserved.'
