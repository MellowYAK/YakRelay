#!/usr/bin/env bash
# Disposable CI machine only: creates the yakrelay account and replaces systemctl.
set -euo pipefail
[[ ${GITHUB_ACTIONS:-} == true && $(id -u) == 0 ]] || { echo 'CI runner as root only'; exit 2; }
! getent passwd yakrelay >/dev/null || { echo 'yakrelay account already exists'; exit 2; }
export PATH=/usr/local/bin:$PATH GOTOOLCHAIN=local HOME=/root
repo=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)
work=$(mktemp -d); mkdir -m 777 /run/yrfix
useradd --create-home --shell /usr/sbin/nologin yakrelay
home=/home/yakrelay; root=$home/.local/share/yakrelay
cat > "$work/main.go" <<'GO'
package main
import ("fmt"; "net/http"; "os")
var version, broken string
func main(){
 if os.Args[1]=="version" {fmt.Println(version); return}
 http.ListenAndServe("127.0.0.1:"+os.Args[1], http.HandlerFunc(func(w http.ResponseWriter, r *http.Request){
  if broken!="" {w.WriteHeader(500); return}
  if r.URL.Path=="/api/v1/me" {w.WriteHeader(401)}
 }))
}
GO
cat > /usr/local/bin/systemctl <<'SH'
#!/usr/bin/env bash
[[ $1 == --user ]] && shift
unit=${!#}; bin=/home/yakrelay/.local/share/yakrelay/current/yakrelay-server
case $unit in yakrelay-dev.service) port=18776;; yakrelay-management.service) port=18780;; yakrelay-mcp-private.service) port=18782;; *) echo "unexpected unit $unit" >> /run/yrfix/violations; exit 1;; esac
pid=$(cat "/run/yrfix/$unit" 2>/dev/null)
case $1 in
 is-active) kill -0 "$pid" 2>/dev/null || [[ -d /proc/$pid && -n $pid ]] && echo active;;
 show) if [[ $3 == MainPID ]]; then echo "$pid"; else echo "{ path=$bin ; argv[]=$bin }"; fi;;
 restart) [[ -z $pid ]] || kill "$pid"; sleep 0.3; run=(); [[ $(id -u) != 0 ]] || run=(setpriv --reuid yakrelay --regid yakrelay --clear-groups)
  "${run[@]}" "$bin" $port </dev/null >/dev/null 2>&1 8>&- 9>&- & echo $! > "/run/yrfix/$unit";;
esac
SH
chmod 755 /usr/local/bin/systemctl
build(){ # name version broken
  mkdir -p "$work/$1"; (cd "$work" && CGO_ENABLED=0 go build -buildvcs=false -ldflags "-X main.version=$2 -X main.broken=$3" -o "$1/yakrelay-server" main.go)
  echo "$2" > "$work/$1/VERSION"; echo "20260101T00000$4Z-abcdef0-clean-0000000$4" > "$work/$1/BUILD_ID"; echo '{}' > "$work/$1/BUILD.json"
  (cd "$work/$1" && sha256sum yakrelay-server VERSION BUILD_ID BUILD.json > SHA256SUMS)
}
build v1 0.1.0-dev.1 '' 1; build v2 0.1.0-dev.2 '' 2; build bad 0.1.0-dev.3 yes 3
first=releases/1111111111111111111111111111111111111111
mkdir -p "$root/$first" "$home/.config/yakrelay"; cp "$work/v1/"{yakrelay-server,VERSION} "$root/$first/"
(cd "$root/$first" && sha256sum yakrelay-server VERSION > SHA256SUMS); ln -s "$first" "$root/current"
echo 'private settings' > "$home/.config/yakrelay/management.json"; chown -R yakrelay: "$home"
settings=$(sha256sum "$home/.config/yakrelay/management.json")
units=(yakrelay-dev.service yakrelay-management.service yakrelay-mcp-private.service)
for u in "${units[@]}"; do systemctl restart "$u"; done; chmod 666 /run/yrfix/*; sleep 1
release(){ # expected-exit upload|- arguments...
  local want=$1 src=$2 d rc=0; shift 2; d=$(mktemp -d /root/.yakrelay-deploy.XXXXXX); [[ $src == - ]] || cp "$src"/* "$d/"
  if [[ $1 == deploy ]]; then set -- deploy "$d"; fi
  bash "$repo/scripts/server-release.sh" "$@" > "$work/out" 2>&1 || rc=$?
  cat "$work/out"; rm -rf "$d"; [[ $rc == "$want" ]] || { echo "exit $rc, expected $want"; exit 1; }
}
has(){ grep -q -- "$1" "$work/out" || { echo "missing: $1"; exit 1; }; }
at(){ [[ $("$root/current/yakrelay-server" version) == "$1" ]] || { echo "current is not $1"; exit 1; }
  for u in "${units[@]}"; do [[ $(readlink "/proc/$(cat "/run/yrfix/$u")/exe") == "$(readlink -f "$root/current")/yakrelay-server" ]] || { echo "$u runs another release"; exit 1; }; done; }

echo '== deploy'; release 0 "$work/v2" deploy; has '"result":"success"'; at 0.1.0-dev.2
pids=$(cat /run/yrfix/yakrelay-*)
echo '== same binary, no restart'; release 0 "$work/v2" deploy; has '"result":"unchanged"'; [[ $pids == "$(cat /run/yrfix/yakrelay-*)" ]]
echo '== damaged upload refused'; cp -r "$work/bad" "$work/damaged"; echo x >> "$work/damaged/yakrelay-server"; release 1 "$work/damaged" deploy; has 'failed their checksum'; at 0.1.0-dev.2
echo '== concurrent deployment refused'; exec 7>/var/lib/yakrelay-deploy/lock; flock 7; release 1 "$work/bad" deploy; has 'another deployment'; exec 7>&-
echo '== unhealthy version reverted'; release 1 "$work/bad" deploy; has '"result":"restored"'; at 0.1.0-dev.2
echo '== rollback'; release 0 - rollback; has '"result":"success"'; at 0.1.0-dev.1
echo '== rollback again returns'; release 0 - rollback; at 0.1.0-dev.2
echo '== status'; release 0 - status; has 'health ok'
[[ $settings == "$(sha256sum "$home/.config/yakrelay/management.json")" && ! -e /run/yrfix/violations ]]
[[ $(stat -c %a /var/lib/yakrelay-deploy/history.jsonl) == 600 && $(wc -l < /var/lib/yakrelay-deploy/history.jsonl) == 5 ]]
echo 'PASS deploy/no-op/checksum/lock/automatic recovery/rollback/settings unchanged'
