#!/bin/sh
# sh gate/go-work-plants.sh: gate/go-work-exact.sh on throwaway repos. A go.mod that go.work lacks is red
# in a plugin's folder, under testdata/ outside record/, and in a folder named record/ outside a plugin's
# testdata/; one at or below a bundle's testdata/record/ is green, counted, and in no member's list. Run
# from the gate's root.
set -eu
here="$(pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "go-work-plants: $*" >&2; exit 1; }
g() { HOME="$tmp" XDG_CONFIG_HOME="$tmp" git -C "$tmp/r" "$@"; }
repo() { # repo: a fresh repo with one module in go.work
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/plugins/a"
  printf 'module example.com/a\n\ngo 1.24\n' > "$tmp/r/plugins/a/go.mod"
  printf 'go 1.24\n\nuse ./plugins/a\n' > "$tmp/r/go.work"
  : > "$tmp/r/go.work.sum"
  g init -q .
}
add() { mkdir -p "$tmp/r/$1"; printf 'module example.com/x\n\ngo 1.24\n' > "$tmp/r/$1/go.mod"; }
check() { g add -A; (cd "$tmp/r" && HOME="$tmp" XDG_CONFIG_HOME="$tmp" sh "$here/gate/go-work-exact.sh") > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
red() { # red <folder>
  repo; add "$1"; check
  [ "$rc" = 1 ] || fail "$1: is not red (exit $rc): $(cat "$tmp/out")"
  grep -q "^go.mod folders: .*\./$1" "$tmp/out" || grep -qx "\./$1" "$tmp/out" || fail "$1: red without its folder: $(cat "$tmp/out")"
  echo "go-work-plants: $1: red"
}
green() { # green <folder>
  repo; add "$1"; check
  [ "$rc" = 0 ] || fail "$1: is red: $(cat "$tmp/out")"
  grep -q '^go-work-exact: skipped 1 go.mod ' "$tmp/out" || fail "$1: the skip is not counted: $(cat "$tmp/out")"
  list="$(cd "$tmp/r" && sh "$here/gate/go-modules.sh" go-tests 2>/dev/null)"
  [ "$list" = plugins/a ] || fail "$1: a member would read $list"
  echo "go-work-plants: $1: green"
}

repo; check
[ "$rc" = 0 ] || fail "control: the clean tree is red: $(cat "$tmp/out")"
grep -q '^go-work-exact: skipped 0 go.mod ' "$tmp/out" || fail "control: no count: $(cat "$tmp/out")"
echo "go-work-plants: control: green"
red plugins/b
red plugins/a/3.0.0/testdata/other
red plugins/a/3.0.0/record
red plugins/a/testdata/record
red testdata/record
green plugins/a/3.0.0/testdata/record
green plugins/a/3.0.0/testdata/record/src/m
