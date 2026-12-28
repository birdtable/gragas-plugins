#!/bin/sh
# sh gate/no-replace.sh [<root>]: no replace directive in any go.mod or go.work at any depth, nor in a modfile of tools/
# (tools/actionlint.mod, tools/gitleaks.mod, tools/hatch.mod: the pinned tools' modfiles reach what the gate builds and runs).
# Red: the file and line, on stderr, begin "no-replace:", and exit 1.
set -eu
root="${1:-.}"
found="$(git -C "$root" ls-files -- 'go.mod' '**/go.mod' 'go.work' '**/go.work' 'tools/*.mod' | while read -r f; do grep -Hn -E '^[[:space:]]*replace([[:space:]]|\()' "$root/$f" || true; done)"
[ -z "$found" ] || { echo "no-replace: a replace is refused, file and line: $found" >&2; exit 1; }
