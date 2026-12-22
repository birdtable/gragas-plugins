#!/bin/sh
# sh gate/leak-plants.sh [HATCH_COMMAND...]: the leak member's read of a pushed plugin.wasm, shown on throwaway repos.
# The word is made up (quenthorbla) and is on a test names list the plant makes itself; the real list is never read,
# printed or copied here. Each repo has a base commit as refs/remotes/origin/main and a head commit that adds one bundle:
#   control   a bundle without the word, the names setting naming the test list           green (exit 0)
#   dirty     a bundle with the word in its bytes, the same setting                       red (exit 1) with the word's file named
#   dirty-one a clean bundle and a dirty one in one push                                  red, the dirty path named
#   big       a bundle of 12 MB, past the size hatch leaves unread by default             green, and red (exit 1) in the secrets
#             step with a key at its end. hatch leak names no file for a key. A text file cannot stand here: one whose diff is
#             past 4 MiB is red before it, in hatch's public-text step.
#   no-setting the names setting unset                                                    red (exit 2), never green
#   no-file   the setting names a file that is not there                                  red (exit 2)
# hatch is HATCH_COMMAND (default: the pinned one, run as the Taskfile's leak member runs it). The size cap is the leak
# member's own, read from its line in Taskfile.yml: a member that loses it, or names another, is red in big.
# Run from the gate's root.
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
cap="$(sed -n 's/^ .* leak --names-list-env GRAGAS_NAMES_FILE .*\(--max-target-megabytes [0-9][0-9]*\).*$/\1/p' "$here/../Taskfile.yml")"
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
  ( cd "$tmp/$r" && env -u GRAGAS_NAMES_FILE "$@" $hatch leak --names-list-env GRAGAS_NAMES_FILE $cap ) > "$tmp/out" 2>&1 && rc=0 || rc=$?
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

# big_wasm <repo> [key]: a plugin.wasm of 12 MB, with a private key at its end when asked. The header and footer are spelled
# in two parts so this file holds no key of its own.
# The key's body is letters alone: hatch leak's public-text step reads random digits between + or / as a
# milestone id now and then, and is then red before the step a plant names.
big_wasm() {
  {
    printf '\000asm\001\000\000\000\n'; yes "a clean line of text" | head -c 12000000; echo
    if [ "${2:-}" = key ]; then
      echo '-----BEGIN PRIVATE'' KEY-----'; head -c 1200 /dev/urandom | base64 | tr -d '\n0-9+/' | fold -w 64; echo; echo '-----END PRIVATE'' KEY-----'
    fi
  } > "$tmp/$1/plugins/alpha/1.0.0/plugin.wasm"
}
for c in clean key; do
  mkrepo "big-$c"; mkdir -p "$tmp/big-$c/plugins/alpha/1.0.0"; big_wasm "big-$c" "$c"
  git -C "$tmp/big-$c" add plugins; push "big-$c"
done
leak big-clean "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "big: a clean bundle of 12 MB is red (exit $rc): $(cat "$tmp/out")"
leak big-key "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 1 ] || fail "big: a key in a bundle of 12 MB is not red with exit 1 (exit $rc), under the leak member's cap ('$cap'): $(cat "$tmp/out")"
grep -q '^hatch leak: secrets refused' "$tmp/out" || fail "big: red, but not in the secrets step: $(cat "$tmp/out")"
echo "leak-plants: big: green without a key, red in the secrets step with one"

leak control "HOME=$tmp"
usage_code; [ "$rc" = 2 ] || fail "no-setting: with GRAGAS_NAMES_FILE unset the read is not exit 2 (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: no-setting: red (exit 2)"

leak control "GRAGAS_NAMES_FILE=$tmp/not-there.txt"
usage_code; [ "$rc" = 2 ] || fail "no-file: a names file that is not there is not exit 2 (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: no-file: red (exit 2)"

echo "leak-plants: every plant is red with its own line and the control is green"
