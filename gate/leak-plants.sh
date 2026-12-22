#!/bin/sh
# sh gate/leak-plants.sh [HATCH_COMMAND...]: the leak member's read of a pushed plugin.wasm, shown on throwaway repos.
# The word is made up (quenthorbla) and is on a test names list the plant makes itself; the real list is never read,
# printed or copied here. Each repo has a base commit as refs/remotes/origin/main and a head commit that adds one bundle:
#   control   a bundle without the word, the names setting naming the test list           green (exit 0)
#   dirty     a bundle with the word in its bytes, the same setting                       red (exit 1) with the word's file named
#   dirty-one a clean bundle and a dirty one in one push                                  red, the dirty path named
#   no-setting the names setting unset                                                    red (exit 2), never green
#   no-file   the setting names a file that is not there                                  red (exit 2)
#   hooks-refused  a push that changes hooks/pre-push, through gate/clean-env.sh          red (exit 1), the file and the setting named
#   hooks-allowed  the same push with HATCH_ALLOW_HOOKS=1 set by its caller, the same way  green
#   hooks-dirty    that setting, and a bundle with the word in the same push              red: it opens no other read
# hatch is HATCH_COMMAND (default: the pinned one, run as the Taskfile's leak member runs it). Run from the gate's root.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
if [ "$#" -gt 0 ]; then
  hatch="$*"
else
  pin="$(sh "$here/read-pins.sh" HATCH_PIN)"
  gopin="$(sh "$here/read-pins.sh" GOTOOLCHAIN)"
  hatch="env GOTOOLCHAIN=$gopin GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable go run github.com/birdtable/hatch/cmd/hatch@$pin"
fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "leak-plants: $*" >&2; exit 1; }
# go run reports its program's exit 2 as its own exit 1 and a line "exit status 2": read both as exit 2.
usage_code() { if [ "$rc" = 1 ] && grep -q '^exit status 2$' "$tmp/out"; then rc=2; fi; }
# A throwaway repo reads no global or system git config and has no hook of its own: HOME and XDG are the temp folder.
# go's caches stay where they are, or the module cache would land (read-only) in the temp folder.
GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
export GOMODCACHE GOCACHE
export HOME="$tmp" XDG_CONFIG_HOME="$tmp"
word=quenthorbla
printf '%s\n' "$word" > "$tmp/names.txt"

mkrepo() { # mkrepo <name>: a repo with one base commit as origin/main
  rm -rf "$tmp/$1"; git init -q -b main "$tmp/$1"
  git -C "$tmp/$1" config user.name plant; git -C "$tmp/$1" config user.email plant@example.org
  printf 'base\n' > "$tmp/$1/README.md"
  # hatch leak's secrets step builds the gitleaks the base ref pins in tools/gitleaks.mod and .sum: the tree's own pair.
  mkdir -p "$tmp/$1/tools"; cp "$here/../tools/gitleaks.mod" "$here/../tools/gitleaks.sum" "$tmp/$1/tools/"
  git -C "$tmp/$1" add README.md tools; git -C "$tmp/$1" commit -q -m base
  git -C "$tmp/$1" update-ref refs/remotes/origin/main HEAD
}
bundle() { # bundle <repo> <name> <middle>: plugins/<name>/1.0.0/plugin.wasm, wasm magic then <middle>
  mkdir -p "$tmp/$1/plugins/$2/1.0.0"
  printf '\000asm\001\000\000\000 %s \000\001' "$3" > "$tmp/$1/plugins/$2/1.0.0/plugin.wasm"
  git -C "$tmp/$1" add "plugins/$2/1.0.0/plugin.wasm"
}
push() { git -C "$tmp/$1" commit -q -m push; }
leak() { # leak <repo>: hatch leak in the repo, the rest of the arguments as env, exit code in $rc, output in $tmp/out
  r="$1"; shift
  ( cd "$tmp/$r" && env -u GRAGAS_NAMES_FILE "$@" $hatch leak --names-list-env GRAGAS_NAMES_FILE ) > "$tmp/out" 2>&1 && rc=0 || rc=$?
}

mkrepo control; bundle control alpha "made-up clean bytes"; push control
leak control "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "control: a bundle without the word is red (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: control: green"

mkrepo dirty; bundle dirty alpha "bytes with $word inside"; push dirty
leak dirty "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 1 ] || fail "dirty: a bundle with the word is not red with exit 1 (exit $rc): $(cat "$tmp/out")"
grep -q 'plugins/alpha/1.0.0/plugin.wasm' "$tmp/out" || fail "dirty: red without the bundle's path: $(cat "$tmp/out")"
if grep -q "$word" "$tmp/out"; then fail "dirty: the word is printed: a read must name the path and never the name"; fi
echo "leak-plants: dirty: red, the path named, the word not printed"

mkrepo dirty-one; bundle dirty-one alpha "made-up clean bytes"; bundle dirty-one beta "bytes with $word inside"; push dirty-one
leak dirty-one "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 1 ] || fail "dirty-one: one dirty bundle of two is not red (exit $rc): $(cat "$tmp/out")"
grep -q 'plugins/beta/1.0.0/plugin.wasm' "$tmp/out" || fail "dirty-one: red without the dirty path: $(cat "$tmp/out")"
if grep -q 'plugins/alpha/1.0.0/plugin.wasm' "$tmp/out"; then fail "dirty-one: the clean bundle is named: $(cat "$tmp/out")"; fi
echo "leak-plants: dirty-one: red for beta alone"

leak control "HOME=$tmp"
usage_code; [ "$rc" = 2 ] || fail "no-setting: with GRAGAS_NAMES_FILE unset the read is not exit 2 (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: no-setting: red (exit 2)"

leak control "GRAGAS_NAMES_FILE=$tmp/not-there.txt"
usage_code; [ "$rc" = 2 ] || fail "no-file: a names file that is not there is not exit 2 (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: no-file: red (exit 2)"

# A push that changes hooks/. Each run goes through gate/clean-env.sh, as the hook's runs do, so the plants hold both that
# hatch refuses such a push and that a caller's HATCH_ALLOW_HOOKS=1 reaches it. The cleaner drops go's cache settings, so
# they are named again after it. The hook file is only content here: no git command of these repos runs it.
cleaned() { # cleaned <repo> [NAME=value...]: hatch leak in the repo through the cleaner, with those set in the caller's environment
  r="$1"; shift
  ( cd "$tmp/$r" && env -u HATCH_ALLOW_HOOKS "GRAGAS_NAMES_FILE=$tmp/names.txt" "$@" sh "$here/clean-env.sh" env "GOMODCACHE=$GOMODCACHE" "GOCACHE=$GOCACHE" $hatch leak --names-list-env GRAGAS_NAMES_FILE ) > "$tmp/out" 2>&1 && rc=0 || rc=$?
}
hookfile() { mkdir -p "$tmp/$1/hooks"; printf '#!/bin/sh\nexit 0\n' > "$tmp/$1/hooks/pre-push"; git -C "$tmp/$1" add hooks/pre-push; }

mkrepo hooks; hookfile hooks; push hooks
cleaned hooks
usage_code; [ "$rc" = 1 ] || fail "hooks-refused: a push that changes hooks/pre-push is not red with exit 1 (exit $rc): $(cat "$tmp/out")"
grep -q 'the push changes hooks/pre-push' "$tmp/out" || fail "hooks-refused: red, but not for the changed hook: $(cat "$tmp/out")"
grep -q 'HATCH_ALLOW_HOOKS' "$tmp/out" || fail "hooks-refused: the refusal does not name the setting: $(cat "$tmp/out")"
echo "leak-plants: hooks-refused: red, the changed hook named"

cleaned hooks HATCH_ALLOW_HOOKS=1
[ "$rc" = 0 ] || fail "hooks-allowed: the caller's HATCH_ALLOW_HOOKS=1 does not let the push of hooks/pre-push pass (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: hooks-allowed: green"

mkrepo hooks-dirty; hookfile hooks-dirty; bundle hooks-dirty alpha "bytes with $word inside"; push hooks-dirty
cleaned hooks-dirty HATCH_ALLOW_HOOKS=1
[ "$rc" = 1 ] || fail "hooks-dirty: with HATCH_ALLOW_HOOKS=1 a bundle with the word is not red with exit 1 (exit $rc): $(cat "$tmp/out")"
grep -q 'plugins/alpha/1.0.0/plugin.wasm' "$tmp/out" || fail "hooks-dirty: red without the bundle's path: $(cat "$tmp/out")"
if grep -q "$word" "$tmp/out"; then fail "hooks-dirty: the word is printed: a read must name the path and never the name"; fi
echo "leak-plants: hooks-dirty: red, the path named, the word not printed"

echo "leak-plants: every plant is red with its own line and each control is green"
