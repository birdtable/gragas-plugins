#!/bin/sh
# sh gate/hatch-staged-plants.sh: gate/hatch-staged.sh on a made-up module cache. A version recorded from the pinned
# commit runs from the cache; another commit's version, a record with no archive and an empty cache each run by commit.
set -eu
here="$(pwd -P)"
pin="$(sh gate/read-pins.sh HATCH_PIN)"
other=0000000000000000000000000000000000000000
tmp="$(mktemp -d "${TMPDIR:-/tmp}/gragas-plugins-hatch-staged.XXXXXX")"
at="$tmp/cache/download/github.com/birdtable/hatch/@v"
trap 'rm -f "$at/v9.9.9.info" "$at/v9.9.9.zip"; rmdir "$at" "$tmp/cache/download/github.com/birdtable/hatch" "$tmp/cache/download/github.com/birdtable" "$tmp/cache/download/github.com" "$tmp/cache/download" "$tmp/cache" "$tmp" 2>/dev/null || :' EXIT
trap 'exit 1' HUP INT TERM
mkdir -p "$at"
fail() { echo "hatch-staged-plants: $*" >&2; exit 1; }
record() { printf '{"Version":"v9.9.9","Origin":{"VCS":"git","Hash":"%s"}}' "$1" >"$at/v9.9.9.info"; }
# want <case> <the end of the printed words>
want() {
	got="$(cd "$here" && env GOMODCACHE="$tmp" sh gate/hatch-staged.sh)" || fail "$1: the script failed"
	case "$got" in
	*"$2") echo "hatch-staged-plants: $1: as wanted" ;;
	*) fail "$1: the words are '$got', not ending '$2'" ;;
	esac
}

want "an empty cache" "cmd/hatch@$pin"
record "$pin"
want "a record with no archive" "cmd/hatch@$pin"
: >"$at/v9.9.9.zip"
want "the pinned commit's version" "cmd/hatch@v9.9.9"
case "$got" in
*" GOPROXY=file://$tmp/cache/download GONOPROXY=none "*) ;;
*) fail "the cached run does not keep go to the cache: '$got'" ;;
esac
record "$other"
want "another commit's version" "cmd/hatch@$pin"
