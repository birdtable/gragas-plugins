#!/bin/sh
# sh gate/oscode-plants.sh (task os-plants): gate/oscode.sh on a copy of the tracked tree, committed as that copy's
# origin/main. The clean copy is green in both halves, calls on one module with an empty list. A planted word and a script that starts an undeclared tool
# are red in words, a planted call is red in calls, in a module and in a _ folder of one, and so is that module with its list gone, each naming what it found. This
# clone's git is not touched.
set -eu
cd "$(dirname "$0")/.."
raw="$(mktemp -d)"; tmp="$(cd "$raw" && pwd -P)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "os-plants: $*" >&2; exit 1; }

copy="$tmp/r"
git checkout-index -a --prefix="$copy/"

GIT_CONFIG_GLOBAL=/dev/null
GIT_CONFIG_NOSYSTEM=1
GIT_AUTHOR_NAME=os-plants GIT_AUTHOR_EMAIL=os-plants@example.invalid
GIT_COMMITTER_NAME=os-plants GIT_COMMITTER_EMAIL=os-plants@example.invalid
export GIT_CONFIG_GLOBAL GIT_CONFIG_NOSYSTEM GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT
unset OSCODE_WRITE
g() { git -C "$copy" "$@"; }
git init -q "$copy"
g add --all --force
g commit -q -m base
g update-ref refs/remotes/origin/main HEAD

module=gate/taskfile
list=gate/oscode-calls/gate-taskfile.txt

# half <argument>...: the copy's gate/oscode.sh, its output in $out and its status in $rc.
half() {
	rc=0
	out="$(sh "$copy/gate/oscode.sh" "$@" 2>&1)" || rc=$?
}
# planted <what> <text> <text> <argument>...: red, and one line of the output holds both texts.
planted() {
	what="$1" first="$2" second="$3"
	shift 3
	half "$@"
	[ "$rc" -ne 0 ] || fail "$what: $1 is green, want red"
	line="$(printf '%s\n' "$out" | grep -F -- "$first" | grep -F -- "$second" | head -1)"
	[ -n "$line" ] || fail "$what: $1 is red, but no line holds $first and $second: $out"
	echo "os-plants: $1 is red as planted: $line"
}

half words
[ "$rc" -eq 0 ] || fail "clean: words is red, want green: $out"
half calls "$module"
[ "$rc" -eq 0 ] || fail "clean: calls is red, want green: $out"
echo "os-plants: clean is green in words and calls"

# The word is spelled in two parts, so this file holds none of its own.
mkdir -p "$copy/$module/planted"
printf 'package planted\n\n// Folder is planted.\nconst Folder = "/t%s/planted"\n' mp > "$copy/$module/planted/word.go"
g add -- "$module/planted/word.go"
planted word planted/word.go path-tmp words
g rm -q -f -- "$module/planted/word.go"

# A tool that gate/oscode-rows.txt does not declare, in a script.
mkdir -p "$copy/$module/planted"
printf '#!/usr/bin/env sh\n%s --version\n' planted-tool > "$copy/$module/planted/tool.sh"
g add -- "$module/planted/tool.sh"
planted "undeclared tool" planted/tool.sh planted-tool words
g rm -q -f -- "$module/planted/tool.sh"

mkdir -p "$copy/$module/planted"
printf 'package planted\n\nimport "os"\n\n// Gone is planted.\nfunc Gone(name string) error { return os.Remove(name) }\n' > "$copy/$module/planted/call.go"
g add -- "$module/planted/call.go"
planted call planted/call.go os.Remove calls "$module"
g rm -q -f -- "$module/planted/call.go"

# A call in a _ folder, which ./... alone would leave out.
half calls gate/installs
[ "$rc" -eq 0 ] || fail "clean: calls of gate/installs is red, want green: $out"
printf 'package configs_test\n\nimport "os"\n\nfunc gone(name string) error { return os.Remove(name) }\n' > "$copy/gate/installs/_configs/planted_test.go"
g add -- gate/installs/_configs/planted_test.go
planted "_ folder" _configs/planted_test.go os.Remove calls gate/installs
g rm -q -f -- gate/installs/_configs/planted_test.go

g rm -q -f -- "$list"
planted "no list" "$list" "is not there" calls "$module"
