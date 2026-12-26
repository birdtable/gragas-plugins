#!/bin/sh
# sh gate/wasm-read.sh [HATCH_COMMAND...]: hatch's leak read over EVERY plugin.wasm the HEAD commit tracks, not only the
# pushed range (hatch leak reads the range alone, so a wasm already on main was never read by it; plugins issue 54:
# every built plugin.wasm is read before push and release). The bytes are committed, by their blobs, into a throwaway
# repo whose base holds none, so hatch's range is the whole set, under the names list GRAGAS_NAMES_FILE holds the path of.
# The list is never read, printed or copied here: hatch is handed the NAME of the variable. Without the setting, or with a
# file that is not there, the member is red, never skipped. Run from the root of the tree to read.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
if [ "$#" -gt 0 ]; then
  hatch="$*"
else
  pin="$(cd "$here/.." && sh gate/read-pins.sh HATCH_PIN)"
  gopin="$(cd "$here/.." && sh gate/read-pins.sh GOTOOLCHAIN)"
  hatch="env GOTOOLCHAIN=$gopin GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable go run github.com/birdtable/hatch/cmd/hatch@$pin"
fi
case "${GRAGAS_NAMES_FILE:-}" in
  /*) ;;
  *) echo "wasm-read: GRAGAS_NAMES_FILE is unset or not an absolute path, so the names read cannot run: this member is red without it, never skipped" >&2; exit 1 ;;
esac
[ -f "$GRAGAS_NAMES_FILE" ] && [ -r "$GRAGAS_NAMES_FILE" ] || { echo "wasm-read: the file GRAGAS_NAMES_FILE names is not a readable file: this member is red without it, never skipped" >&2; exit 1; }
root="$(git rev-parse --show-toplevel)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
# The listing keeps its own status (a failed ls-tree is red, never an empty green). An empty list is green only while
# RELEASES names no release, and red once it does. Each file is read as its raw blob by its object id from the listing (git cat-file blob):
# no archive, no checkout and no filter, so no .gitattributes line (working-tree-encoding, eol, ident, export-subst) and
# no core.autocrlf can change the bytes read from the bytes a release ships. A record is "<mode> <type> <oid>TAB<path>",
# NUL-ended; a path holding a newline would break the lines, and is red.
tab="$(printf '\t')"
git -C "$root" ls-tree -r -z HEAD > "$tmp/all" || { echo "wasm-read: git ls-tree of HEAD failed: nothing was read, so this member is red" >&2; exit 1; }
nul="$(tr -cd '\000' < "$tmp/all" | wc -c | tr -d ' ')"
tr '\000' '\n' < "$tmp/all" > "$tmp/all.nl"
lines="$(wc -l < "$tmp/all.nl" | tr -d ' ')"
[ "$nul" = "$lines" ] || { echo "wasm-read: a tracked path holds a newline, so the listing cannot be read line by line: this member is red" >&2; exit 1; }
grep -E "^[0-7]+ blob [0-9a-f]+${tab}plugins/[^/]+/[^/]+/plugin\.wasm\$" "$tmp/all.nl" > "$tmp/list" || true
n="$(wc -l < "$tmp/list" | tr -d ' ')"
if [ "$n" -eq 0 ]; then
  # No bundle yet is green only while RELEASES names no release (a tag <name>/v*, whatever its number: a plugin's version does
  # not say which contract it speaks); once it names one the tree holds its plugin.wasm, so none tracked is red (the rule
  # of gate/plugins.sh).
  # A RELEASES the tree does not hold names no release. One it holds must be read, and grep ends 0 (found), 1 (none)
  # or 2 (an error that stops this member, never a "none").
  : > "$tmp/released"
  if git -C "$root" cat-file -e HEAD:RELEASES 2>/dev/null; then
    git -C "$root" show HEAD:RELEASES > "$tmp/released" || { echo "wasm-read: RELEASES of HEAD could not be read: this member is red" >&2; exit 1; }
  fi
  rel=0
  grep -q -E '^[^ #]+/v[0-9]' "$tmp/released" || rel=$?
  case "$rel" in
    0)
    echo "wasm-read: the tree of HEAD tracks no plugins/<name>/<version>/plugin.wasm, and RELEASES names a release: this member is red" >&2; exit 1
      ;;
    1) ;;
    *) echo "wasm-read: grep of RELEASES ended $rel, so the rule is not decided: this member is red" >&2; exit 1 ;;
  esac
  echo "wasm-read: no plugin.wasm tracked yet, and RELEASES names no release: nothing to read"; exit 0
fi
# The throwaway repo has its own config: no user config, hook template, signing or HOME of the caller reaches its commits.
r="$tmp/repo"
mkdir "$tmp/home" "$tmp/notemplate"
tgit() { env HOME="$tmp/home" XDG_CONFIG_HOME="$tmp/home" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$r" -c user.name=wasm-read -c user.email=wasm-read@example.org -c commit.gpgsign=false "$@"; }
env HOME="$tmp/home" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1 git init -q --template="$tmp/notemplate" -b main "$r"
# hatch leak's secrets step builds the gitleaks the base ref pins in tools/gitleaks.mod and .sum: the tree's own pair.
mkdir -p "$r/tools"
git -C "$root" show HEAD:tools/gitleaks.mod > "$r/tools/gitleaks.mod"
git -C "$root" show HEAD:tools/gitleaks.sum > "$r/tools/gitleaks.sum"
printf 'base\n' > "$r/README.md"
tgit add README.md tools
tgit commit -q -m base
tgit update-ref refs/remotes/origin/main HEAD
m=0
while IFS= read -r line; do
  path="${line#*"${tab}"}"
  oid="${line%%"${tab}"*}"; oid="${oid##* }"
  mkdir -p "$r/$(dirname "$path")"
  git -C "$root" cat-file blob "$oid" > "$r/$path" || { echo "wasm-read: git cat-file of a tracked plugin.wasm failed: this member is red" >&2; exit 1; }
  tgit add -- "$path"
  m=$((m + 1))
done < "$tmp/list"
[ "$m" = "$n" ] || { echo "wasm-read: the listing found $n plugin.wasm and $m were read: this member is red" >&2; exit 1; }
tgit commit -q -m "every tracked plugin.wasm"
GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
export GOMODCACHE GOCACHE
# No size cap on the secrets step: hatch's default, 10 MB, leaves a larger plugin.wasm unread by it and stays green.
echo "wasm-read: reading $n tracked plugin.wasm"
( cd "$r" && env -u HATCH_HOOK_REFS HOME="$tmp" XDG_CONFIG_HOME="$tmp" $hatch leak --names-list-env GRAGAS_NAMES_FILE --max-target-megabytes 0 )
