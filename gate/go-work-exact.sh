#!/bin/sh
# sh gate/go-work-exact.sh: in the current folder's repository, go.work's use lines are every folder that
# gate/go-modules.sh lists, and nothing else; go.work.sum is committed; no go.work lies below the root.
set -eu
here="$(cd "$(dirname "$0")" && pwd)"
fail() { echo "go-work-exact: $*" >&2; exit 1; }
nested="$(git ls-files -- '**/go.work')"
[ -z "$nested" ] || fail "a go.work below the root is taken by go for its folder and seen by no member: $nested"
dirs="$(sh "$here/go-modules.sh" go-work-exact)"
mods="$(printf '%s\n' "$dirs" | sed -e '/^$/d' -e 's|^|./|' -e 's|^\./\.$|.|' | sort)"
if [ ! -f go.work ]; then
  [ -z "$mods" ] || fail "modules exist but go.work is missing: $mods"
  exit 0
fi
git ls-files --error-unmatch go.work go.work.sum >/dev/null 2>&1 || fail "go.work and go.work.sum must both be committed"
uses="$(awk '/^use[[:space:]]*\(/{b=1;next} b&&/^\)/{b=0} b{print $1;next} /^use[[:space:]]+[^(]/{print $2}' go.work | sed 's|/$||' | sort)"
if [ "$uses" != "$mods" ]; then
  echo "go-work-exact: go.work's use lines are not exactly the folders with a go.mod" >&2
  echo "use: $uses" >&2
  echo "go.mod folders: $mods" >&2
  exit 1
fi
