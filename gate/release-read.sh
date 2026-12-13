#!/bin/sh
# sh gate/release-read.sh <built plugin.wasm> <path it is released under>: the release's read of the bundle it built,
# the same hatch leak read a push gives a plugin.wasm it adds. The file is put as that path in a throwaway repo (a base
# commit that holds this tree's tools/gitleaks.mod and .sum, as origin/main, and a head commit that adds the file), and
# the pinned hatch (HATCH_PIN) reads it against the patterns and the names list GRAGAS_NAMES_FILE holds the path of. The
# names list is private: it is never read, printed or copied here, and hatch is handed the variable's NAME. The read
# is red, never skipped, when the setting is unset or names no readable file. Each refusal is one line on stderr
# that begins "release-read:" and exits 1; hatch's own lines name the path and never a name.
# HATCH_COMMAND (the plants) replaces the pinned hatch with another command.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
red() { echo "release-read: $*" >&2; exit 1; }
[ $# -eq 2 ] || red "usage: sh gate/release-read.sh <built plugin.wasm> <path it is released under>"
file="$1" path="$2"
[ -f "$file" ] || red "$file is not a file"
case "${GRAGAS_NAMES_FILE:-}" in
  /*) ;;
  *) red "GRAGAS_NAMES_FILE is unset or not an absolute path, so the names read of $path cannot run: a release that cannot read the names has not read the bundle" ;;
esac
[ -f "$GRAGAS_NAMES_FILE" ] && [ -r "$GRAGAS_NAMES_FILE" ] || red "the file GRAGAS_NAMES_FILE names is not a readable file: the bundle $path has not been read"
if [ -n "${HATCH_COMMAND:-}" ]; then
  hatch="$HATCH_COMMAND"
else
  pin="$(sh "$here/read-pins.sh" HATCH_PIN)" || red "the pins are refused"
  gopin="$(sh "$here/read-pins.sh" GOTOOLCHAIN)" || red "the pins are refused"
  hatch="env GOTOOLCHAIN=$gopin GOFLAGS=-mod=mod GOWORK=off GOPRIVATE=github.com/birdtable go run github.com/birdtable/hatch/cmd/hatch@$pin"
fi
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
trap 'exit 1' HUP INT TERM
names="$GRAGAS_NAMES_FILE"
# go's caches stay where they are, and the throwaway repo reads no global or system git config.
GOMODCACHE="$(go env GOMODCACHE)" GOCACHE="$(go env GOCACHE)"
export GOMODCACHE GOCACHE
export HOME="$tmp" XDG_CONFIG_HOME="$tmp"
r="$tmp/repo"
git init -q -b main "$r" || red "a throwaway repo could not be made"
git -C "$r" config user.name release-read
git -C "$r" config user.email release-read@example.org
mkdir -p "$r/tools"
cp "$here/../tools/gitleaks.mod" "$here/../tools/gitleaks.sum" "$r/tools/"
printf 'base\n' > "$r/README.md"
git -C "$r" add README.md tools
git -C "$r" commit -q -m base
git -C "$r" update-ref refs/remotes/origin/main HEAD
mkdir -p "$r/$(dirname "$path")"
cp "$file" "$r/$path"
git -C "$r" add "$path"
git -C "$r" commit -q -m bundle
# shellcheck disable=SC2086
if ! (cd "$r" && env GRAGAS_NAMES_FILE="$names" $hatch leak --names-list-env GRAGAS_NAMES_FILE) > "$tmp/out" 2>&1; then
  cat "$tmp/out" >&2
  red "hatch leak refuses the built $path (above): a bundle that reads dirty is not released"
fi
echo "release-read: $path read clean"
