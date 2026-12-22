#!/bin/sh
# sh gate/wasm-read-plants.sh [HATCH_COMMAND...]: the wasm-read member's read of the plugin.wasm a tree already tracks, shown on
# throwaway repos. The word is made up (quenthorbla) and is on a test names list the plant makes itself; the real list is never
# read, printed or copied here. Each repo tracks its wasm in a commit that is also its origin/main, so the pushed range is empty:
#   control   a tracked plugin.wasm without the word                  green (exit 0)
#   dirty     a tracked plugin.wasm carrying the word, already on main red (nonzero), the path named, the word not printed
#   no-setting the names setting unset                                red, never green
#   no-file   the setting names a file that is not there              red
#   quoted    a dirty plugin.wasm under a folder with a space and a non-ASCII letter   red, read, not skipped
#   attrs     a committed .gitattributes (working-tree-encoding, or text eol=crlf) over a dirty plugin.wasm   red: the raw blob is read
#   big       a tracked plugin.wasm of 12 MB: green, and red in the secrets step with a key at its end: no size cap leaves it unread
#   no-list   a repo whose HEAD does not list (no commit)             red, never green with nothing read
#   empty     a repo whose HEAD tracks no plugin.wasm, RELEASES names no contract-3 release   green: nothing to read
#   empty-released   the same, RELEASES names fixture/v3.0.0           red, never green with nothing read
# Run from the gate's root.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
if [ "$#" -gt 0 ]; then hatchargs="$*"; else hatchargs=""; fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
fail() { echo "wasm-read-plants: $*" >&2; exit 1; }
GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
export GOMODCACHE GOCACHE
export HOME="$tmp" XDG_CONFIG_HOME="$tmp"
word=quenthorbla
printf '%s\n' "$word" > "$tmp/names.txt"
mkrepo() { # mkrepo <name> <middle>: one commit, tracked as plugins/alpha/2.0.0/plugin.wasm, and it is origin/main
  rm -rf "$tmp/$1"; git init -q -b main "$tmp/$1"
  git -C "$tmp/$1" config user.name plant; git -C "$tmp/$1" config user.email plant@example.org
  mkdir -p "$tmp/$1/tools" "$tmp/$1/plugins/alpha/2.0.0"
  cp "$here/../tools/gitleaks.mod" "$here/../tools/gitleaks.sum" "$tmp/$1/tools/"
  printf '\000asm\001\000\000\000 %s \000\001' "$2" > "$tmp/$1/plugins/alpha/2.0.0/plugin.wasm"
  git -C "$tmp/$1" add tools plugins
  git -C "$tmp/$1" commit -q -m main
  git -C "$tmp/$1" update-ref refs/remotes/origin/main HEAD
}
read_() { # read_ <repo> <env...>: the member in the repo; exit code in $rc, output in $tmp/out
  r="$1"; shift
  ( cd "$tmp/$r" && env -u GRAGAS_NAMES_FILE "$@" sh "$here/wasm-read.sh" $hatchargs ) > "$tmp/out" 2>&1 && rc=0 || rc=$?
}
mkrepo control "made-up clean bytes"
read_ control "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "control: a tracked wasm without the word is red (exit $rc): $(cat "$tmp/out")"
echo "wasm-read-plants: control: green"
mkrepo dirty "bytes with $word inside"
read_ dirty "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" != 0 ] || fail "dirty: a tracked wasm with the word, already on main, is green: $(cat "$tmp/out")"
grep -q 'plugins/alpha/2.0.0/plugin.wasm' "$tmp/out" || fail "dirty: red without the bundle's path: $(cat "$tmp/out")"
if grep -q "$word" "$tmp/out"; then fail "dirty: the word is printed: a read must name the path and never the name"; fi
echo "wasm-read-plants: dirty: red, the path named, the word not printed"
read_ control "HOME=$tmp"
[ "$rc" != 0 ] || fail "no-setting: with GRAGAS_NAMES_FILE unset the member is green"
echo "wasm-read-plants: no-setting: red"
read_ control "GRAGAS_NAMES_FILE=$tmp/not-there.txt"
[ "$rc" != 0 ] || fail "no-file: a names file that is not there is green"
echo "wasm-read-plants: no-file: red"
mkrepo quoted "made-up clean bytes"
mkdir -p "$tmp/quoted/plugins/b$(printf '\303\251')ta/2.0 0"
printf '\000asm\001\000\000\000 bytes with %s inside \000\001' "$word" > "$tmp/quoted/plugins/b$(printf '\303\251')ta/2.0 0/plugin.wasm"
git -C "$tmp/quoted" add plugins
git -C "$tmp/quoted" commit -q -m quoted
read_ quoted "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" != 0 ] || fail "quoted: a dirty plugin.wasm under a folder that needs quoting is green (skipped): $(cat "$tmp/out")"
grep -q 'reading 2 tracked plugin.wasm' "$tmp/out" || fail "quoted: the read did not take both files: $(cat "$tmp/out")"
if grep -q "$word" "$tmp/out"; then fail "quoted: the word is printed"; fi
echo "wasm-read-plants: quoted: red, both files read"
# big_wasm <repo> [key]: a plugin.wasm of 12 MB, with a private key at its end when asked. The header and footer are spelled
# in two parts so this file holds no key of its own.
big_wasm() {
  {
    printf '\000asm\001\000\000\000\n'; yes "a clean line of text" | head -c 12000000; echo
    if [ "${2:-}" = key ]; then
      echo '-----BEGIN PRIVATE'' KEY-----'; head -c 1200 /dev/urandom | base64 | tr -d '\n0-9+/' | fold -w 64; echo; echo '-----END PRIVATE'' KEY-----'
    fi
  } > "$tmp/$1/plugins/alpha/2.0.0/plugin.wasm"
}
for c in clean key; do
  mkrepo "big-$c" "made-up clean bytes"; big_wasm "big-$c" "$c"
  git -C "$tmp/big-$c" add plugins; git -C "$tmp/big-$c" commit -q -m big
done
read_ big-clean "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "big: a clean plugin.wasm of 12 MB is red (exit $rc): $(cat "$tmp/out")"
read_ big-key "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" != 0 ] || fail "big: a key in a plugin.wasm of 12 MB is green: $(cat "$tmp/out")"
grep -q '^hatch leak: secrets refused' "$tmp/out" || fail "big: red, but not in the secrets step: $(cat "$tmp/out")"
echo "wasm-read-plants: big: green without a key, red in the secrets step with one"
rm -rf "$tmp/nolist"; git init -q -b main "$tmp/nolist"
read_ nolist "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" != 0 ] || fail "no-list: a HEAD that does not list is green"
grep -q 'ls-tree' "$tmp/out" || fail "no-list: red without the listing's line: $(cat "$tmp/out")"
echo "wasm-read-plants: no-list: red"
rm -rf "$tmp/empty"; git init -q -b main "$tmp/empty"
git -C "$tmp/empty" config user.name plant; git -C "$tmp/empty" config user.email plant@example.org
printf 'base\n' > "$tmp/empty/README.md"; git -C "$tmp/empty" add README.md; git -C "$tmp/empty" commit -q -m base
read_ empty "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" = 0 ] || fail "empty: a tree with no plugin.wasm and no contract-3 release is red (exit $rc): $(cat "$tmp/out")"
grep -q 'no plugin.wasm tracked yet' "$tmp/out" || fail "empty: green without its line: $(cat "$tmp/out")"
echo "wasm-read-plants: empty: green, nothing to read"
printf 'fixture/v3.0.0 a b c\n' > "$tmp/empty/RELEASES"; git -C "$tmp/empty" add RELEASES; git -C "$tmp/empty" commit -q -m released
read_ empty "GRAGAS_NAMES_FILE=$tmp/names.txt"
[ "$rc" != 0 ] || fail "empty-released: a tree with no plugin.wasm, where RELEASES names a contract-3 release, is green"
grep -q 'tracks no' "$tmp/out" || fail "empty-released: red without its line: $(cat "$tmp/out")"
echo "wasm-read-plants: empty-released: red"
# A filter on the tree must not change what is read: the wasm is committed raw first, the attributes line after it.
for kind in encoding eol; do
  mkrepo "attrs-$kind" "bytes with $word inside"
  case "$kind" in
    encoding) printf 'plugin.wasm working-tree-encoding=UTF-16LE\n' > "$tmp/attrs-$kind/.gitattributes" ;;
    eol) printf '* text eol=crlf\n' > "$tmp/attrs-$kind/.gitattributes" ;;
  esac
  git -C "$tmp/attrs-$kind" add .gitattributes
  git -C "$tmp/attrs-$kind" commit -q -m attrs
  read_ "attrs-$kind" "GRAGAS_NAMES_FILE=$tmp/names.txt"
  [ "$rc" != 0 ] || fail "attrs-$kind: a dirty plugin.wasm under a committed .gitattributes is green: $(cat "$tmp/out")"
  grep -q 'plugins/alpha/2.0.0/plugin.wasm' "$tmp/out" || fail "attrs-$kind: red without the path: $(cat "$tmp/out")"
  if grep -q "$word" "$tmp/out"; then fail "attrs-$kind: the word is printed"; fi
  echo "wasm-read-plants: attrs-$kind: red, the raw blob read"
done
echo "wasm-read-plants: every plant is red and the control is green"
