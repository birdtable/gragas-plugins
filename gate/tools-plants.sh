#!/bin/sh
# sh gate/tools-plants.sh: the plants of the release-program pins. The members fetch zizmor and ast-grep through the
# pinned hatch (hatch tools fetch), which reads tools.yaml and holds both the archive and the program to their sha256.
#   0. The control: tools.yaml as it is fetches zizmor and places a program. Without it a red below proves nothing.
#   1. Every archive sum one digit off: the fetch is refused, in hatch's words for an archive off its pin, and no program is placed.
#   2. Every program sum one digit off: the fetch is refused, in hatch's words for a program off its pin, and no program is placed.
# A plant counts only on those words ("the archive has sha256 <sum>, and the pin is <sum>", "zizmor has sha256 <sum>, and the
# pin is <sum>", the program being zizmor.exe on windows), so a network error or a bad flag, which also exits non-zero, is never taken for a refusal.
# The control and each plant fetch into a folder of their own, so a program a member placed in .tools/bin is no part of it.
set -eu

here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM

go_pin=$(sh "$here/gate/read-pins.sh" GOTOOLCHAIN)
hatch_pin=$(sh "$here/gate/read-pins.sh" HATCH_PIN)
goos="$(env GOTOOLCHAIN="$go_pin" go env GOOS)"
platform="$goos/$(env GOTOOLCHAIN="$go_pin" go env GOARCH)"
# The program is the archive's member tools.yaml names for the platform: zizmor.exe on windows, which hatch's refusal names.
program=zizmor
if [ "$goos" = windows ]; then program=zizmor.exe; fi
fail=0
red() { echo "tools-plants: $*" >&2; fail=1; }

# fetch <name> <pins file>: zizmor into $tmp/<name>/bin by the pinned hatch; prints nothing, returns hatch's status.
fetch() {
  mkdir -p "$tmp/$1"
  env GOTOOLCHAIN="$go_pin" GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable \
    go run "github.com/birdtable/hatch/cmd/hatch@$hatch_pin" tools fetch -C "$tmp/$1" --pins "$2" --bin "$tmp/$1/bin" --platform "$platform" zizmor >"$tmp/$1/out" 2>&1
}

# off <key> <out file>: tools.yaml with the first digit of every <key> sum changed.
off() {
  awk -v key="$1:" '$1 == key { c = substr($2, 1, 1); r = (c == "0") ? "1" : "0"; sub($2, r substr($2, 2)) } { print }' "$here/tools.yaml" >"$2"
  cmp -s "$here/tools.yaml" "$2" && red "the $1 plant changed no line of tools.yaml, so it proves nothing"
  return 0
}

fetch control "$here/tools.yaml" || red "the control did not fetch zizmor from tools.yaml as it is: $(cat "$tmp/control/out")"
[ -e "$tmp/control/bin/$program" ] || red "the control placed no $program"

for key in archive sha256; do
  case "$key" in
    archive) who="the archive" ;;
    sha256) who="$program" ;;
  esac
  # the name as a pattern: the dot of zizmor.exe is a literal dot, never any character
  who_re="$(printf '%s' "$who" | sed 's/[.]/\\./g')"
  off "$key" "$tmp/$key.yaml"
  if fetch "plant-$key" "$tmp/$key.yaml"; then
    red "a tools.yaml with every $key sum one digit off was fetched"
  elif ! grep -Eq "refused https://[^ ]+: $who_re has sha256 [0-9a-f]{64}, and the pin is [0-9a-f]{64}\$" "$tmp/plant-$key/out"; then
    red "a tools.yaml with every $key sum one digit off failed, but not with hatch's refusal of $who off its pin: $(cat "$tmp/plant-$key/out")"
  fi
  [ ! -e "$tmp/plant-$key/bin/$program" ] || red "a program was placed from a tools.yaml with every $key sum one digit off"
done

[ "$fail" -eq 0 ] || exit 1
echo "tools-plants: the control fetches zizmor, and a pin with its archive sum or its program sum one digit off is refused with no program placed"
