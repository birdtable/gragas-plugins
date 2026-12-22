#!/bin/sh
# sh gate/home-paths-plants.sh (task home-paths-plants): gate/home-paths.sh over repositories made here.
# Each form is red, so is a line or a file added and removed again, a commit message and a merge's
# resolution; a listed name and a placeholder are green; and no refusal repeats the name. The paths are
# put together at run time, so this file holds none that the check would refuse.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
base="$(mktemp -d "${TMPDIR:-/tmp}/gragas-plugins-home-plants.XXXXXX")"
trap 'find "$base" -depth -delete' EXIT
GIT_AUTHOR_NAME=plant GIT_AUTHOR_EMAIL=plant@example.invalid GIT_COMMITTER_NAME=plant GIT_COMMITTER_EMAIL=plant@example.invalid
export GIT_AUTHOR_NAME GIT_AUTHOR_EMAIL GIT_COMMITTER_NAME GIT_COMMITTER_EMAIL
n=nobody-planted
listed=someone
h=/home
u=/Users
b='\'
bad=0

g() { git -C "$repo" -c core.hooksPath=/dev/null -c commit.gpgsign=false -c core.autocrlf=false "$@"; }
commit() { g add -A && g commit -q --allow-empty -m "$1"; }
fresh() {
	repo="$base/$1"
	git init -q -b main "$repo"
	echo base >"$repo/base.txt"
	commit base
	g update-ref refs/remotes/origin/main HEAD
}
check() { rc=0; sh "$here/home-paths.sh" "$repo" "$here/home-paths.allow" >"$base/out" 2>&1 || rc=$?; }
fail() {
	echo "home-paths-plants: $1" >&2
	sed 's/^/  /' "$base/out" >&2
	bad=1
}
# red <name of the case> <the place the refusal must name>
red() {
	check
	[ "$rc" -eq 1 ] || fail "$1: exit $rc, not red"
	grep -q -F -- "$2" "$base/out" || fail "$1: the refusal does not name $2"
	if grep -q -F -- "$n" "$base/out"; then
		: >"$base/out"
		fail "$1: the refusal repeats the name"
	fi
}
green() {
	check
	[ "$rc" -eq 0 ] || fail "$1: exit $rc, not green"
}
# form <name of the case> <the line that holds the path>
form() {
	fresh "$1"
	printf 'first\n%s\n' "$2" >"$repo/f.txt"
	commit add
	red "$1" "f.txt:2 in commit"
}

form linux "cd $h/$n/src"
form mac "cd $u/$n/src"
form windows "C:${b}Users${b}$n${b}src"
form escaped "\"C:${b}${b}Users${b}${b}$n${b}${b}src\""
form forward "C:$u/$n/src"
form lower-drive "c:${b}users${b}$n"
form no-drive "${b}Users${b}$n${b}src"
form ends-at-name "HOME=$h/$n"
form ends-a-sentence "It is $u/$n."
form file-url "file://$h/$n/a"
form after-a-listed-one "$h/$listed/a:$h/$n/b"
form starts-like-a-listed-one "$h/${listed}-else/a"

fresh removed
echo "$h/$n/a" >"$repo/f.txt"
commit add
echo clean >"$repo/f.txt"
commit remove
red removed "f.txt:1 in commit"

fresh deleted
echo "$h/$n/a" >"$repo/f.txt"
commit add
g rm -q f.txt
commit delete
red deleted "f.txt:1 in commit"

fresh attributes
echo 'f.txt -diff' >"$repo/.gitattributes"
echo "$h/$n/a" >"$repo/f.txt"
commit add
red attributes "f.txt:1 in commit"

fresh message
commit "a subject

built in $h/$n/a"
red message "line 3"

fresh merge
g switch -q -c side
echo side >"$repo/s.txt"
commit side
g switch -q main
g merge -q --no-ff --no-commit side >/dev/null 2>&1
echo "$h/$n/a" >"$repo/resolved.txt"
commit merge
red merge "resolved.txt:1 in commit"

fresh listed
printf '%s\n' "$h/$listed/a" "$u/me" "C:${b}Users${b}test${b}a" "C:${b}${b}Users${b}${b}x" >"$repo/f.txt"
commit "built in $h/$listed/a"
green listed

fresh placeholders
printf '%s\n' "$h/<name>/a" "$u/\$USER/a" "$u/.../a" "$u/…/a" "$h/{user}" "$h/*/a" "$h/" "GET /users/$n" >"$repo/f.txt"
commit add
green placeholders

# What origin/main already holds is not this push's.
fresh on-main
echo "$h/$n/a" >"$repo/f.txt"
commit add
g update-ref refs/remotes/origin/main HEAD
echo more >>"$repo/f.txt"
commit more
green on-main

[ "$bad" -eq 0 ]
