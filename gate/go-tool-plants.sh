#!/bin/sh
# sh gate/go-tool-plants.sh: gate/go-tool.sh on copies of the tree's own files, for gitleaks and for hatch. The control names
# a program, and names it again with no proxy to ask, as a commit's scan runs it. Each plant is red with go's own line: a
# mod with no tool, a mod that does not require the tool's module, a mod that moved without its sum, a sum without the
# version, a sum one character off, and a missing mod. A replace in either mod is gate/no-replace-plants.sh's.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "go-tool-plants: $*" >&2; exit 1; }
fresh() {
  rm -rf "$tmp/r"; mkdir -p "$tmp/r/gate" "$tmp/r/tools"
  cp "$here/gate/go-tool.sh" "$here/gate/read-pins.sh" "$here/gate/pins.conf" "$tmp/r/gate/"
  cp "$here/tools/$tool.mod" "$here/tools/$tool.sum" "$tmp/r/tools/"
}
run() { env "$@" sh "$tmp/r/gate/go-tool.sh" "$tool" > "$tmp/out" 2>&1 && rc=0 || rc=$?; }
edit() { # edit <mod|sum> <awk program>: the program over the copy, with m the tool's module and v a version it never had; a plant that changes nothing is red
  awk -v m="$module" -v v="$never" "$2" "$here/tools/$tool.$1" > "$tmp/r/tools/$tool.$1"
  if cmp -s "$here/tools/$tool.$1" "$tmp/r/tools/$tool.$1"; then fail "$tool: a plant changed no line of tools/$tool.$1, so it proves nothing"; fi
}
want_red() { # want_red <case> <text in the line>
  run GOFLAGS=
  [ "$rc" != 0 ] || fail "$tool: $1: is not red: $(cat "$tmp/out")"
  grep -q -F "$2" "$tmp/out" || fail "$tool: $1: red without its own line ($2): $(cat "$tmp/out")"
  echo "go-tool-plants: $tool: $1: red: $(head -1 "$tmp/out")"
}

for tool in gitleaks hatch; do
  case "$tool" in
    gitleaks) module=github.com/zricethezav/gitleaks/v8 never=v8.99.9 ;;
    hatch) module=github.com/birdtable/hatch never=v0.99.9 ;;
  esac

  fresh; run GOFLAGS=-mod=mod
  [ "$rc" = 0 ] || fail "$tool: control: the tree's own mod and sum are red: $(cat "$tmp/out")"
  cmp -s "$here/tools/$tool.sum" "$tmp/r/tools/$tool.sum" || fail "$tool: control: the sum was rewritten"
  run GOPROXY=off GONOPROXY=none
  [ "$rc" = 0 ] || fail "$tool: offline: a version the module cache holds asks a remote: $(cat "$tmp/out")"
  echo "go-tool-plants: $tool: control: green, and green again with no proxy"

  fresh; edit mod '$1 != "tool"'
  want_red "no-tool" "no such tool \"$tool\""

  fresh; edit mod '$1 != m'
  want_red "no-require" "no required module provides package $module"

  fresh; edit mod '$1 == m { print "\t" m " " v " // indirect"; next } { print }'
  want_red "mod-alone" "missing go.sum entry"

  fresh; edit sum '$1 != m'
  want_red "sum-without-version" "missing go.sum entry"

  fresh; edit sum '$1 == m && $2 !~ /\/go[.]mod$/ { c = substr($3, 4, 1); $3 = "h1:" (c == "A" ? "B" : "A") substr($3, 5) } { print }'
  want_red "sum-off" "checksum mismatch"

  fresh; rm "$tmp/r/tools/$tool.mod"
  want_red "no-mod" "$tool.mod: no such file"
done
echo "go-tool-plants: every plant is red with its own line and the controls are green"
