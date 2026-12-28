#!/bin/sh
# sh gate/pins-plants.sh: gate/read-pins.sh on copies of the tree's own pins file. The control is green;
# GRAGAS_PIN in the old form (a tag) and GRAGAS_PIN one digit short of a full commit are each red with
# "pins: GRAGAS_PIN is not there once, as one full commit". The private gragas module is run under GOPRIVATE,
# which turns the checksum database off, so only a commit names its bytes: a pattern widened back to take a
# tag turns these red. Run from the gate's root.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "pins-plants: $*" >&2; exit 1; }
line="pins: GRAGAS_PIN is not there once, as one full commit"
fresh() { rm -rf "$tmp/r"; mkdir -p "$tmp/r/gate"; cp "$here/gate/read-pins.sh" "$here/gate/pins.conf" "$tmp/r/gate/"; }
run() { (cd "$tmp/r" && sh gate/read-pins.sh) > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
want_red() { # want_red <case>
  [ "$rc" != 0 ] || fail "$1: is not red: $(cat "$tmp/out")"
  grep -q "$line" "$tmp/out" || fail "$1: red without its own line ($line): $(cat "$tmp/out")"
  echo "pins-plants: $1: red: $(head -1 "$tmp/out")"
}
setpin() { awk -v v="$1" '/^GRAGAS_PIN=/ { print "GRAGAS_PIN=" v; next } { print }' "$tmp/r/gate/pins.conf" > "$tmp/pins" && cp "$tmp/pins" "$tmp/r/gate/pins.conf"; }

fresh; run
[ "$rc" = 0 ] || fail "control: the tree's own pins file is red: $(cat "$tmp/out")"
echo "pins-plants: control: green"

fresh; setpin v0.8.2; run
want_red "gragas-by-tag"

fresh; setpin "$(awk -F= '/^GRAGAS_PIN=/ { print substr($2, 2) }' "$here/gate/pins.conf")"; run
want_red "gragas-39-digits"
