#!/bin/sh
# sh gate/gitleaks-pair-plants.sh: gate/gitleaks-pair.sh on copies of the tree's own files. The control is green; each plant is
# red with its own line: a pin that moved alone, a mod that moved alone, a mod with no gitleaks, a sum without the
# version, and a missing mod. Run from the gate's root.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "gitleaks-pair-plants: $*" >&2; exit 1; }
fresh() { rm -rf "$tmp/r"; mkdir -p "$tmp/r/gate" "$tmp/r/tools"; cp "$here/gate/read-pins.sh" "$here/gate/pins.conf" "$tmp/r/gate/"; cp "$here/tools/gitleaks.mod" "$here/tools/gitleaks.sum" "$tmp/r/tools/"; }
run() { sh "$here/gate/gitleaks-pair.sh" "$tmp/r" > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
want_red() { # want_red <case> <text in the line>
  [ "$rc" = 1 ] || fail "$1: is not red (exit $rc): $(cat "$tmp/out")"
  grep -q "$2" "$tmp/out" || fail "$1: red without its own line ($2): $(cat "$tmp/out")"
  echo "gitleaks-pair-plants: $1: red: $(head -1 "$tmp/out")"
}

fresh; run
[ "$rc" = 0 ] || fail "control: the tree's own pair is red: $(cat "$tmp/out")"
echo "gitleaks-pair-plants: control: green"

fresh; awk '/^GITLEAKS_PIN=/ { print "GITLEAKS_PIN=v8.99.9"; next } { print }' "$tmp/r/gate/pins.conf" > "$tmp/pins" && cp "$tmp/pins" "$tmp/r/gate/pins.conf"; run
want_red "pin-alone" "move them together"

fresh; awk '$1 == "github.com/zricethezav/gitleaks/v8" { print "\tgithub.com/zricethezav/gitleaks/v8 v8.99.9 // indirect"; next } { print }' "$tmp/r/tools/gitleaks.mod" > "$tmp/mod" && cp "$tmp/mod" "$tmp/r/tools/gitleaks.mod"; run
want_red "mod-alone" "move them together"

fresh; awk '$1 != "github.com/zricethezav/gitleaks/v8" { print }' "$tmp/r/tools/gitleaks.mod" > "$tmp/mod" && cp "$tmp/mod" "$tmp/r/tools/gitleaks.mod"; run
want_red "no-gitleaks" "does not name github.com/zricethezav/gitleaks/v8 once"

fresh; awk '$1 != "github.com/zricethezav/gitleaks/v8" { print }' "$tmp/r/tools/gitleaks.sum" > "$tmp/sum" && cp "$tmp/sum" "$tmp/r/tools/gitleaks.sum"; run
want_red "sum-without-version" "holds no h1 line"

fresh; printf 'replace github.com/zricethezav/gitleaks/v8 => ../elsewhere\n' >> "$tmp/r/tools/gitleaks.mod"; run
want_red "replace" "holds a replace"

fresh; rm "$tmp/r/tools/gitleaks.mod"; run
want_red "no-mod" "there is no tools/gitleaks.mod"
echo "gitleaks-pair-plants: every plant is red with its own line and the control is green"
