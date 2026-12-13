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
# The listing keeps its own status (a failed ls-tree is red, never an empty green), is NUL-separated so a path that
# needs quoting is not skipped, and an empty list is red: the tree always holds plugin.wasm files.
git -C "$root" ls-tree -r -z --name-only HEAD > "$tmp/all" || { echo "wasm-read: git ls-tree of HEAD failed: nothing was read, so this member is red" >&2; exit 1; }
grep -z -E '^plugins/[^/]+/[^/]+/plugin\.wasm$' "$tmp/all" > "$tmp/list" || true
n="$(tr -cd '\000' < "$tmp/list" | wc -c | tr -d ' ')"
[ "$n" -gt 0 ] || { echo "wasm-read: the tree of HEAD tracks no plugins/<name>/<version>/plugin.wasm: this member is red, since a plugins tree holds some" >&2; exit 1; }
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
# The committed bytes of HEAD's plugins/, from git archive; the files found must be as many as the listing found.
git -C "$root" archive --format=tar -o "$tmp/plugins.tar" HEAD plugins || { echo "wasm-read: git archive of HEAD plugins failed" >&2; exit 1; }
tar -x -C "$r" -f "$tmp/plugins.tar"
find "$r/plugins" -mindepth 3 -maxdepth 3 -name plugin.wasm -type f -print0 > "$tmp/found"
m="$(tr -cd '\000' < "$tmp/found" | wc -c | tr -d ' ')"
[ "$m" = "$n" ] || { echo "wasm-read: the listing found $n plugin.wasm and the archive $m: this member is red" >&2; exit 1; }
xargs -0 env HOME="$tmp/home" GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null GIT_CONFIG_NOSYSTEM=1 git -C "$r" add -- < "$tmp/found"
tgit commit -q -m "every tracked plugin.wasm"
GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
export GOMODCACHE GOCACHE
echo "wasm-read: reading $n tracked plugin.wasm"
( cd "$r" && env -u HATCH_HOOK_REFS HOME="$tmp" XDG_CONFIG_HOME="$tmp" $hatch leak --names-list-env GRAGAS_NAMES_FILE )
