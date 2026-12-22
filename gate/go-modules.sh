#!/bin/sh
# sh gate/go-modules.sh <member>: the folder of every tracked go.mod of the repository in the current
# folder, one a line. A go.mod at plugins/<name>/<version>/testdata/record/ or below it is an input of a
# recording and no module here: it is left out, and <member> says on stderr how many were.
set -eu
inputs='^plugins/[^/]*/[^/]*/testdata/record/'
all="$(git ls-files -- 'go.mod' '**/go.mod')"
skipped="$(printf '%s\n' "$all" | grep -c "$inputs" || true)"
echo "$1: skipped $skipped go.mod at or below plugins/<name>/<version>/testdata/record/" >&2
printf '%s\n' "$all" | { grep -v "$inputs" || true; } | while read -r f; do
  [ -z "$f" ] || dirname "$f"
done
