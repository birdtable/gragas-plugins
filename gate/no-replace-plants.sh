#!/bin/sh
# sh gate/no-replace-plants.sh: gate/no-replace.sh on throwaway repos. The control (a go.mod and three modfiles of tools/ with no replace)
# is green; a replace in go.mod, in go.work, in a nested go.mod, in tools/actionlint.mod, in tools/gitleaks.mod and in tools/hatch.mod is red,
# each naming its file. Run from the gate's root.
set -eu
here="$(pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "no-replace-plants: $*" >&2; exit 1; }
repo() { # repo: a fresh repo with the clean files, committed to nothing (ls-files reads the index)
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/sub" "$tmp/r/tools"
  printf 'module example.com/a\n\ngo 1.24\n' > "$tmp/r/go.mod"
  printf 'module example.com/b\n\ngo 1.24\n' > "$tmp/r/sub/go.mod"
  printf 'go 1.24\n\nuse .\n' > "$tmp/r/go.work"
  printf 'module tools\n\ngo 1.24\n' > "$tmp/r/tools/actionlint.mod"
  printf 'module tools\n\ngo 1.24\n' > "$tmp/r/tools/gitleaks.mod"
  printf 'module tools\n\ngo 1.24\n' > "$tmp/r/tools/hatch.mod"
}
index() { HOME="$tmp" XDG_CONFIG_HOME="$tmp" git -C "$tmp/r" init -q . && HOME="$tmp" XDG_CONFIG_HOME="$tmp" git -C "$tmp/r" add go.mod go.work sub/go.mod tools/actionlint.mod tools/gitleaks.mod tools/hatch.mod; }
check() { sh "$here/gate/no-replace.sh" "$tmp/r" > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
red() { # red <case> <file>
  [ "$rc" = 1 ] || fail "$1: is not red (exit $rc): $(cat "$tmp/out")"
  grep -q "no-replace: a replace is refused, file and line: .*$2:" "$tmp/out" || fail "$1: red without its file ($2): $(cat "$tmp/out")"
  echo "no-replace-plants: $1: red: $(head -1 "$tmp/out")"
}
plant() { printf 'replace example.com/x => ../x\n' >> "$tmp/r/$2"; index; check; red "$1" "$2"; }

repo; index; check
[ "$rc" = 0 ] || fail "control: clean files are red: $(cat "$tmp/out")"
echo "no-replace-plants: control: green"
repo; plant "go.mod" go.mod
repo; plant "go.work" go.work
repo; plant "nested go.mod" sub/go.mod
repo; plant "tools/actionlint.mod" tools/actionlint.mod
repo; plant "tools/gitleaks.mod" tools/gitleaks.mod
repo; plant "tools/hatch.mod" tools/hatch.mod
echo "no-replace-plants: every plant is red with its file and the control is green"
