#!/bin/sh
# sh gate/hatch-pair.sh [<root>]: the two hatch pins are one. gate/pins.conf's HATCH_PIN is the commit a reviewer reads;
# tools/hatch.mod and tools/hatch.sum are what `hatch hook arm` builds the clone's armed hatch from (task hooks).
# Red: the mod holds a replace or names no hatch version once; go says that version is not HATCH_PIN's commit; the sum
# holds no line for that version with the module sum go gives. Each refusal is one line on stderr, "hatch-pair: ...".
set -eu
root="${1:-.}"
module=github.com/birdtable/hatch
red() { echo "hatch-pair: $*" >&2; exit 1; }
pin="$(cd "$root" && sh gate/read-pins.sh HATCH_PIN)" || red "the pins are refused"
go_pin="$(cd "$root" && sh gate/read-pins.sh GOTOOLCHAIN)" || red "the pins are refused"
mod="$root/tools/hatch.mod"
sum="$root/tools/hatch.sum"
[ -f "$mod" ] || red "there is no tools/hatch.mod"
[ -f "$sum" ] || red "there is no tools/hatch.sum"
rep="$(grep -n -E '^[[:space:]]*replace([[:space:]]|\()' "$mod" || true)"
[ -z "$rep" ] || red "tools/hatch.mod holds a replace, which would change the hatch task hooks builds (line: $rep)"
version="$(awk -v m="$module" '$1 == m { print $2 } $1 == "require" && $2 == m { print $3 }' "$mod")"
[ -n "$version" ] && [ "$(printf '%s\n' "$version" | wc -l | tr -d ' ')" = 1 ] || red "tools/hatch.mod does not name $module once with a version"
case "$version" in *[!A-Za-z0-9.+-]*) red "tools/hatch.mod's hatch version is not a version" ;; esac
info="$(env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=mod GOPRIVATE=github.com/birdtable go mod download -json "$module@$version")" ||
  red "go could not download hatch $version: $info"
printf '%s\n' "$info" | grep -q -F "\"Hash\": \"$pin\"" || red "tools/hatch.mod holds hatch $version, which go does not record at gate/pins.conf's HATCH_PIN: move them together"
h1="$(printf '%s\n' "$info" | awk -F'"' '$2 == "Sum" { print $4 }')"
[ -n "$h1" ] && grep -q -x -F "$module $version $h1" "$sum" || red "tools/hatch.sum holds no line for hatch $version with its module sum"
echo "hatch-pair: gate/pins.conf and tools/hatch.mod both hold hatch $version"
