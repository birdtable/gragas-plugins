#!/bin/sh
# sh gate/go-tool.sh <tool> [<program>]: build the program tools/<tool>.mod pins, held to tools/<tool>.sum, and print its
# path. <program> is its name where that is not the modfile's.
# go refuses -modfile in workspace mode, and with GOWORK=off it wants a go.mod to find a module root: a one-line one in
# .tools/<tool>, which git ignores. The pin is the -modfile, never that file. GOFLAGS=-mod=readonly over the hooks'
# -mod=mod, so the sum is held, never rewritten. A version the module cache holds is built with no remote asked.
set -eu
tool="${1:?usage: sh gate/go-tool.sh <tool> [<program>]}"
name="${2:-$tool}"
cd "$(dirname "$0")/.."
go_pin="$(sh gate/read-pins.sh GOTOOLCHAIN)"
mkdir -p ".tools/$tool"
[ -f ".tools/$tool/go.mod" ] || printf 'module tools\n' > ".tools/$tool/go.mod"
program="$(env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go -C ".tools/$tool" tool -modfile="../../tools/$tool.mod" -n "$name")"
# On windows go prints backslashes, and sh runs a program by its path only when the path holds a slash.
case "$program" in
[A-Za-z]:\\*) program="$(printf '%s\n' "$program" | tr '\\' '/')" ;;
esac
[ -x "$program" ] || { echo "go-tool: go tool named no $name program from tools/$tool.mod" >&2; exit 1; }
printf '%s\n' "$program"
