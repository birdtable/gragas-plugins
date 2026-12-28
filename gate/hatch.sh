#!/bin/sh
# THROWAWAY, never to land: with HATCH_BREAK=1, which only TestAWrongSumIsNotPlaced and gate/secrets-plants.sh set, this runs
# hatch v0.31.0 with three checks taken out, to see that they go red. Every other caller gets the pinned hatch.
set -eu
hatch="$(sh "$(dirname "$0")/go-tool.sh" hatch)"
go_pin="$(cd "$(dirname "$0")/.." && sh gate/read-pins.sh GOTOOLCHAIN)"
[ "${HATCH_BREAK:-}" = 1 ] || exec env GOTOOLCHAIN="$go_pin" "$hatch" "$@"

root="$(cd "$(dirname "$0")/.." && pwd)"
# The first changed program finished in a tree is kept under a name of its own, which the pinned road never reads: later calls run it.
once="$root/.tools/hatch-checks-out$(env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go env GOEXE)"
[ ! -f "$once" ] || exec env GOTOOLCHAIN="$go_pin" "$once" "$@"
src="$(cd "$root/.tools/hatch" && env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go list -modfile=../../tools/hatch.mod -m -f '{{.Dir}}' github.com/birdtable/hatch | tr '\\' '/')"
[ -f "$src/internal/tools/tools.go" ] || { echo "break: go list named no source folder of hatch" >&2; exit 3; }
out="$(mktemp -d "$root/.tools/broken.XXXXXX")"
cp -R "$src/." "$out/"
chmod -R u+w "$out"
# take_out <file> <text on exactly one line> <what stands there instead>
take_out() {
	[ "$(grep -c -F -- "$2" "$out/$1")" = 1 ] || { echo "break: $1 does not hold '$2' on exactly one line" >&2; exit 3; }
	sed "s/$2/$3/" "$out/$1" > "$out/edited" && mv "$out/edited" "$out/$1"
}
take_out internal/tools/tools.go 'got != p.Archive {' 'false \&\& got != p.Archive {'
take_out internal/tools/tools.go 'got != p.SHA256 {' 'false \&\& got != p.SHA256 {'
take_out internal/secrets/secrets.go 'withoutAuthor(res.Stdout)' 'res.Stdout'
(cd "$out" && env GOTOOLCHAIN="$go_pin" GOWORK=off GOFLAGS=-mod=readonly go build -trimpath -buildvcs=false -o ./out/ ./cmd/hatch) >&2
for f in "$out"/out/hatch*; do hatch="$f"; done
# Several calls may build at once: the first whole program renamed to the name stays, and the others run it. mv's status is
# not read, since a taken name is an error on one system and none on another: what counts is that the program is there.
mv -n "$hatch" "$once" || :
[ -f "$once" ] || { echo "break: the changed hatch is built, but could not be renamed to $once" >&2; exit 3; }

exec env GOTOOLCHAIN="$go_pin" "$once" "$@"
