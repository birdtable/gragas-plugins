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
#   home-*    a home path with a made-up account name, in each written form, in a line a later commit takes out, or in
#             a commit message                                                            red, the name not printed
#             home-control, a placeholder in the name's place                             green
# hatch is HATCH_COMMAND (default: the pinned one, run as the Taskfile's leak member runs it). The size cap is the leak
# member's own, read from its line in Taskfile.yml: a member that loses it, or names another, is red in big.
# Run from the gate's root.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
hatch_cmd="$*"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "leak-plants: $*" >&2; exit 1; }
# A HATCH_COMMAND that is a go run reports its program's exit 2 as its own exit 1 and a line "exit status 2": read both as exit 2.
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
  ( cd "$tmp/$r" && env -u GRAGAS_NAMES_FILE "$@" ${hatch_cmd:-sh "$here/hatch.sh"} leak --names-list-env GRAGAS_NAMES_FILE $cap ) > "$tmp/out" 2>&1 && rc=0 || rc=$?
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

# A home path with an account name, in a line or a commit message, is refused by hatch leak's public-text step. The name
# is made up, and each path is spelled with the variable, so this file holds none.
who=vexmordant
note() { # note <repo> <line> <message>: one commit that writes <line> to note.txt
  printf '%s\n' "$2" > "$tmp/$1/note.txt"
  git -C "$tmp/$1" add note.txt; git -C "$tmp/$1" commit -q -m "$3"
}
refused() { # refused <repo>: red in public-text for a home path, the name not printed
  leak "$1" "GRAGAS_NAMES_FILE=$tmp/names.txt"
  [ "$rc" = 1 ] || fail "$1: a home path is not red with exit 1 (exit $rc): $(cat "$tmp/out")"
  grep -q 'a home folder path' "$tmp/out" || fail "$1: red, but not for the home path: $(cat "$tmp/out")"
  if grep -q "$who" "$tmp/out"; then fail "$1: the account name is printed"; fi
  echo "leak-plants: $1: red, the name not printed"
}
home() { # home <repo> <line>: a push of one commit that adds <line>
  mkrepo "$1"; note "$1" "$2" push; refused "$1"
}
home home-linux "/home/$who/x"
home home-mac "/Users/$who/x"
home home-ends-at-name "cd /Users/$who"
home home-windows "C:\\Users\\$who\\x"
home home-windows-escaped "C:\\\\Users\\\\$who\\\\x"
home home-windows-forward "C:/Users/$who/x"
home home-escaped-slash "\\/home\\/$who\\/x"
mkrepo home-removed; note home-removed "/home/$who/x" push; note home-removed "taken out" "take it out"; refused home-removed
mkrepo home-message; note home-message "a clean line" "built in /home/$who/x"; refused home-message
mkrepo home-control; note home-control "/home/<name>/x and /Users/user/x" push
leak home-control "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "home-control: a placeholder is red (exit $rc): $(cat "$tmp/out")"
echo "leak-plants: home-control: green"

echo "leak-plants: every plant is red with its own line and the control is green"
