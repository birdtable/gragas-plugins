#!/bin/sh
# sh gate/hooks-arm-plants.sh: `task hooks` in a throwaway clone of the tree's own files, never in this one.
#   0. The plant can fail: armed as before (core.hooksPath=hooks), a push from a checkout of a commit with no
#      hooks/ goes through unchecked.
#   1. task hooks replaces that value with the install in the git dir, and task armed is green.
#   2. From the same checkout, an annotated tag and a branch are each refused by the installed pre-push, and the
#      remote takes neither.
#   3. A core.hooksPath that is neither is refused and left as it is.
#   4. gate/hatch-pair.sh is red on a pin that moved alone and on a sum without the version.
set -eu
here="$(cd "$(dirname "$0")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "hooks-arm-plants: $*" >&2; exit 1; }
go_pin="$(cd "$here" && sh gate/read-pins.sh GOTOOLCHAIN)"
task_pin="$(cd "$here" && sh gate/read-pins.sh TASK_PIN)"

mkdir "$tmp/clone"
git -C "$here" checkout-index --all --prefix="$tmp/clone/"
# From here no variable of the caller's may point git at another repository.
unset GIT_DIR GIT_WORK_TREE GIT_INDEX_FILE GIT_OBJECT_DIRECTORY GIT_COMMON_DIR GIT_PREFIX \
  GIT_ALTERNATE_OBJECT_DIRECTORIES GIT_CONFIG GIT_CONFIG_PARAMETERS GIT_CONFIG_COUNT

g() { git -C "$tmp/clone" -c user.name=plant -c user.email=plant@example.invalid -c commit.gpgsign=false -c tag.gpgsign=false "$@"; }
task() {
  (
    cd "$tmp/clone" || exit 1
    env GOTOOLCHAIN="$go_pin" GOFLAGS=-mod=mod GOWORK=off go run "github.com/go-task/task/v3/cmd/task@${task_pin}" "$1"
  ) >"$tmp/out" 2>&1
}
remote_has() { [ -n "$(git -C "$tmp/origin.git" for-each-ref "$1")" ]; }

git init -q --bare "$tmp/origin.git"
git init -q "$tmp/clone"
[ "$(g rev-parse --show-toplevel)" -ef "$tmp/clone" ] || fail "the throwaway clone is not its own top level"
g symbolic-ref HEAD refs/heads/main
g add -A
g commit -q -m base
g remote add origin "$tmp/origin.git"
g push -q origin main
g fetch -q origin

# A commit of one file and no hooks/, as a built release is, and an annotated tag on it.
blob="$(echo '{}' | g hash-object -w --stdin)"
tree="$(printf '100644 blob %s\tbundle.json\n' "$blob" | g mktree)"
built="$(g commit-tree "$tree" -p HEAD -m built)"
g tag -a -m built v0.0.1 "$built"

g config --local core.hooksPath hooks
g checkout -q "$built"
[ ! -e "$tmp/clone/hooks" ] || fail "control: the checkout still holds hooks/"
g push -q origin refs/tags/v0.0.1 >"$tmp/out" 2>&1 || fail "control: the old arming refused the push, so the plant proves nothing: $(cat "$tmp/out")"
remote_has refs/tags/v0.0.1 || fail "control: the old arming's push did not land"
echo "hooks-arm-plants: control: armed at hooks/, a commit with no hooks/ is pushed unchecked"
g push -q origin :refs/tags/v0.0.1
g checkout -q main

task hooks || fail "task hooks failed: $(cat "$tmp/out")"
armed_at="$(g config --local --get core.hooksPath)"
[ "$armed_at" != hooks ] && [ "${armed_at##*/}" = hatch-hooks ] || fail "task hooks left core.hooksPath at '$armed_at'"
task armed || fail "task armed is red after task hooks: $(cat "$tmp/out")"

g checkout -q "$built"
# The annotated tag by its own name, and a branch at the same commit.
for ref in refs/tags/v0.0.1 "$built:refs/heads/built"; do
  if g push origin "$ref" >"$tmp/out" 2>&1; then fail "$ref: pushed"; fi
  grep -q 'holds no gate/export.sh' "$tmp/out" || fail "$ref: not refused by the installed pre-push: $(cat "$tmp/out")"
  ! remote_has "${ref##*:}" || fail "$ref: the remote took it"
  echo "hooks-arm-plants: ${ref##*:}: red: $(grep -m1 'holds no gate/export.sh' "$tmp/out")"
done
g checkout -q main

g config --local core.hooksPath "$tmp/elsewhere"
if task hooks; then fail "task hooks replaced a core.hooksPath that was not its own"; fi
[ "$(g config --local --get core.hooksPath)" = "$tmp/elsewhere" ] || fail "a refused task hooks changed core.hooksPath"
if task armed; then fail "task armed is green on another core.hooksPath"; fi
echo "hooks-arm-plants: another core.hooksPath: refused and left"

fresh() { rm -rf "$tmp/r"; mkdir -p "$tmp/r/gate" "$tmp/r/tools"; cp "$here/gate/read-pins.sh" "$here/gate/pins.conf" "$tmp/r/gate/"; cp "$here/tools/hatch.mod" "$here/tools/hatch.sum" "$tmp/r/tools/"; }
pair() { sh "$here/gate/hatch-pair.sh" "$tmp/r" >"$tmp/out" 2>&1; }
fresh; pair || fail "hatch-pair control: red on the tree's own pair: $(cat "$tmp/out")"
fresh; awk '/^HATCH_PIN=/ { print "HATCH_PIN=0000000000000000000000000000000000000000"; next } { print }' "$here/gate/pins.conf" >"$tmp/r/gate/pins.conf"
if pair; then fail "hatch-pair: green on a pin that moved alone"; fi
grep -q 'move them together' "$tmp/out" || fail "hatch-pair pin-alone: red without its own line: $(cat "$tmp/out")"
fresh; awk '!($1 == "github.com/birdtable/hatch" && $2 !~ /go\.mod$/)' "$here/tools/hatch.sum" >"$tmp/r/tools/hatch.sum"
if pair; then fail "hatch-pair: green on a sum without the version"; fi
grep -q 'holds no line for hatch' "$tmp/out" || fail "hatch-pair sum: red without its own line: $(cat "$tmp/out")"
echo "hooks-arm-plants: green"
