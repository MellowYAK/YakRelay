#!/usr/bin/env bash
set -euo pipefail
[[ $(uname -s) == Linux && $(id -u) != 0 ]] || { echo 'Run the fixture as a non-root Linux user'; exit 2; }
ctl_source=$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")/.." && pwd -P)/scripts/serverctl.sh
sandbox=$(mktemp -d); trap 'rm -rf -- "$sandbox"' EXIT
export HOME="$sandbox" XDG_DATA_HOME="$sandbox/data" XDG_CONFIG_HOME="$sandbox/config" XDG_STATE_HOME="$sandbox/state" GOTOOLCHAIN=local
cd "$sandbox"
git init -q -b main upstream
git -C upstream config user.name fixture; git -C upstream config user.email fixture@example.invalid
mkdir -p upstream/scripts upstream/cmd/yakrelay-server
cp "$ctl_source" upstream/scripts/serverctl.sh
printf 'module example.invalid/test\n\ngo 1.23.0\n' > upstream/go.mod
cat > upstream/cmd/yakrelay-server/main.go <<'GO'
package main
import ("fmt"; "os")
func main(){ if len(os.Args)==2 && os.Args[1]=="version" {fmt.Println("0.1.0-dev.1")} }
GO
printf '0.1.0-dev.1\n' > upstream/VERSION
git -C upstream add .; git -C upstream commit -qm first
git clone -q upstream checkout
git -C checkout remote set-url origin https://github.com/MellowYAK/YakRelay.git
git -C checkout config url."file://$HOME/upstream".insteadOf https://github.com/MellowYAK/YakRelay.git
ctl="$HOME/checkout/scripts/serverctl.sh"; bash "$ctl" install
root="$XDG_DATA_HOME/yakrelay"; cfg="$XDG_CONFIG_HOME/yakrelay"; state="$XDG_STATE_HOME/yakrelay"
first=$(readlink "$root/current"); printf 'admin settings\n' > "$cfg/admin.conf"; printf 'user database fixture\n' > "$state/users.db"; before=$(sha256sum "$cfg/admin.conf" "$state/users.db")
printf '0.1.0-dev.2\n' > upstream/VERSION; sed -i 's/0.1.0-dev.1/0.1.0-dev.2/g' upstream/cmd/yakrelay-server/main.go
git -C upstream add .; git -C upstream commit -qm second
bash "$ctl" update; second=$(readlink "$root/current"); test "$first" != "$second"; test "$(readlink "$root/previous")" = "$first"; test "$("$root/current/yakrelay-server" version)" = 0.1.0-dev.2
bash "$ctl" update; test "$(readlink "$root/current")" = "$second"
printf 'not valid Go\n' > upstream/cmd/yakrelay-server/main.go; git -C upstream add .; git -C upstream commit -qm broken
if bash "$ctl" update; then echo 'broken build unexpectedly activated'; exit 1; fi
test "$(readlink "$root/current")" = "$second"; bash "$ctl" rollback; test "$(readlink "$root/current")" = "$first"; test "$("$root/current/yakrelay-server" version)" = 0.1.0-dev.1
[[ "$before" = "$(sha256sum "$cfg/admin.conf" "$state/users.db")" ]]
bash "$ctl" status; echo 'PASS install/update/idempotence/broken build/rollback/config+state hashes'
