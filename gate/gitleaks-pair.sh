#!/bin/sh
# sh gate/gitleaks-pair.sh [<root>]: the two gitleaks pins agree. gate/pins.conf's GITLEAKS_PIN is the gitleaks version a
# reviewer reads; tools/gitleaks.mod and tools/gitleaks.sum are what is built from it (go tool, by its own go.sum): by the
# secrets members from this tree, and by hatch leak's secrets step from the base ref. One version, written twice, so a
# move of one is red until the other moves with it.
# Red: the mod holds a replace; the pin and the mod's version differ; the mod names no gitleaks version once; the sum holds no h1 line for
# that version's module and go.mod. Each refusal is one line on stderr that begins "gitleaks-pair:" and exits 1.
set -eu
root="${1:-.}"
red() { echo "gitleaks-pair: $*" >&2; exit 1; }
pin="$(cd "$root" && sh gate/read-pins.sh GITLEAKS_PIN)" || red "the pins are refused"
mod="$root/tools/gitleaks.mod"
sum="$root/tools/gitleaks.sum"
[ -f "$mod" ] || red "there is no tools/gitleaks.mod"
[ -f "$sum" ] || red "there is no tools/gitleaks.sum"
rep="$(grep -n -E '^[[:space:]]*replace([[:space:]]|\()' "$mod" || true)"
[ -z "$rep" ] || red "tools/gitleaks.mod holds a replace, which would change the gitleaks hatch leak builds (line: $rep)"
found="$(awk '$1 == "github.com/zricethezav/gitleaks/v8" || ($1 == "require" && $2 == "github.com/zricethezav/gitleaks/v8") { v = ($1 == "require") ? $3 : $2; print v }' "$mod")"
[ -n "$found" ] && [ "$(printf '%s\n' "$found" | wc -l | tr -d ' ')" = 1 ] || red "tools/gitleaks.mod does not name github.com/zricethezav/gitleaks/v8 once with a version"
[ "$found" = "$pin" ] || red "tools/gitleaks.mod holds gitleaks $found and gate/pins.conf pins $pin: move them together"
awk -v v="$pin" '$1 == "github.com/zricethezav/gitleaks/v8" && $2 == v "/go.mod" { m = 1 } $1 == "github.com/zricethezav/gitleaks/v8" && $2 == v { z = 1 } END { exit !(m && z) }' "$sum" ||
  red "tools/gitleaks.sum holds no h1 line for gitleaks $pin and its go.mod"
echo "gitleaks-pair: gate/pins.conf and tools/gitleaks.mod both hold gitleaks $pin"
