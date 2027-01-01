#!/bin/sh
# sh gate/oscode.sh words|calls [<module>...]: hatch oscode, of the hatch tools/oscode.mod pins, over this tree. It has a
# pin of its own, so it moves apart from tools/hatch.mod. words reads every file git tracks. calls loads one module at a
# time, each module of go.work, tests included, and holds each to its own list, gate/oscode-calls/<folder>.txt (a slash
# written as a dash), and so is each _ folder of a module that holds Go. gate/oscode-project.txt names the build tags
# calls loads with. A module or such a folder with no list is red, and so every module keeps its file, an empty one too: a list that
# first appears is taken whole. Module folders after calls read those alone (gate/oscode-plants.sh). With OSCODE_WRITE
# set to a reason the lists are rewritten first (hatch's own --write).
set -eu
cd "$(dirname "$0")/.."
half="${1:?usage: sh gate/oscode.sh words|calls [<module>...]}"
shift
reason="${OSCODE_WRITE:-}"
go_pin="$(sh gate/read-pins.sh GOTOOLCHAIN)"
hatch="$(sh gate/go-tool.sh oscode hatch)"
# hatch loads each module with GOWORK=off, so a module's go.mod requires what its _ folders import. go mod tidy
# leaves those folders out and would drop such a row: the call is then red.
# GOFLAGS=-mod=readonly over the hooks' -mod=mod holds the sum of the hatch being run.
run() { env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly GOPRIVATE=github.com/birdtable "$hatch" oscode "$@"; }
case "$half" in
words)
	run words --list gate/oscode-words.txt --words gate/oscode-rows.txt ${reason:+--write "$reason"}
	;;
calls)
	modules="${*:-$(sed -n 's|^[[:space:]]*\./||p' go.work)}"
	[ -n "$modules" ] || { echo "oscode: go.work names no module" >&2; exit 1; }
	red=0
	# one <module> <list name> [<pattern>]
	one() {
		echo "oscode calls: $1 ${3:-}"
		list="gate/oscode-calls/$(printf '%s' "$2" | tr '/' '-').txt"
		run calls -C "$1" -list "$list" -project gate/oscode-project.txt ${reason:+-write "$reason"} ${3:+"$3"} || red=1
	}
	for m in $modules; do
		one "$m" "$m"
		# ./... leaves out a folder whose name starts with _ and hatch does not name it, so each tracked one that
		# holds Go is a call of its own, with a list of its own. In one call with ./... an unread file would not be red.
		for d in $(git ls-files -- "$m/*.go" | sed -n "s|^$m/\(.*\)/[^/]*$|\1|p" | grep -E '(^|/)_' | sort -u); do
			one "$m" "$m/$d" "./$d"
		done
	done
	exit "$red"
	;;
*)
	echo "oscode: the half is words or calls, not $half" >&2
	exit 2
	;;
esac
