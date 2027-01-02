#!/usr/bin/env bash
# A trial, never merged: the built script in a workspace of two projects, with real pnpm and Conftest.
set -uo pipefail

work=$(mktemp -d)
built="$work/built"
mkdir -p "$built"
out="$built"
command -v cygpath >/dev/null && out=$(cygpath -m "$built")
(cd plugins/conftest && TRIAL_OUT="$out" GOWORK=off go test -count=1 -v -run '^TestTrialWritesTheLicencePolicy$' .) || exit 1
pnpm --version
bad=0

project() { # project <dir> <dependency of a> <dependency of b> [line of the workspace file]
  mkdir -p "$1/a" "$1/b" "$1/.gragas/presets/conftest"
  cp "$built"/* "$1/.gragas/presets/conftest/"
  echo '{"name":"root","private":true}' >"$1/package.json"
  printf 'packages:\n  - a\n  - b\n%s\n' "${4:-}" >"$1/pnpm-workspace.yaml"
  printf '{"name":"a","version":"1.0.0","dependencies":{%s}}\n' "$2" >"$1/a/package.json"
  printf '{"name":"b","version":"1.0.0","dependencies":{%s}}\n' "$3" >"$1/b/package.json"
  printf 'node_modules/\n' >"$1/.gitignore"
  (cd "$1" && git init --quiet && pnpm install --silent --no-frozen-lockfile && git add -A)
}

# sums: the names and sums of the project's own files, git's and pnpm's folders apart.
sums() {
  find . \( -name .git -o -name node_modules \) -prune -o -print | LC_ALL=C sort | while IFS= read -r p; do
    if [ -f "$p" ]; then printf '%s %s\n' "$(cksum <"$p")" "$p"; else printf 'entry %s\n' "$p"; fi
  done
}

ask() { # ask <name> <dir> <green|red> [what the output holds]
  code=0
  before=$(cd "$2" && sums)
  said=$(cd "$2" && sh .gragas/presets/conftest/run.sh 2>&1) || code=$?
  if [ "$before" != "$(cd "$2" && sums)" ]; then
    echo "TRIAL $1: WRONG, the run changed the project's files"
    diff <(echo "$before") <(cd "$2" && sums)
    bad=1
  fi
  got=red
  [ "$code" -eq 0 ] && got=green
  verdict=ok
  [ "$got" = "$3" ] || verdict=WRONG
  grep -q -F -- "${4:-}" <<<"$said" || verdict=WRONG
  echo "TRIAL $1: $verdict, ended $code, wanted $3 ${4:-}"
  echo "$said"
  [ "$verdict" = ok ] || bad=1
}

mit='"ms":"2.1.3"'
project "$work/good" "$mit" "$mit"
ask good "$work/good" green

project "$work/licence" "$mit" '"semver":"7.6.3"'
ask bad-licence-in-b "$work/licence" red 'licence ISC: semver'

project "$work/missing" "$mit" "$mit"
printf '{"name":"b","version":"1.0.0","dependencies":{"ms":"2.1.3","is-number":"7.0.0"}}\n' >"$work/missing/b/package.json"
ask declared-not-installed "$work/missing" red

project "$work/none" "" ""
ask no-package "$work/none" red

project "$work/optional" "$mit" "$mit" 'optional: false'
printf '{"name":"b","version":"1.0.0","optionalDependencies":{"semver":"7.6.3"}}\n' >"$work/optional/b/package.json"
(cd "$work/optional" && pnpm install --silent --no-frozen-lockfile --optional)
ask optional-false-in-workspace "$work/optional" red 'licence ISC: semver'

project "$work/dev" "$mit" "$mit" 'dev: true'
printf '{"name":"b","version":"1.0.0","optionalDependencies":{"semver":"7.6.3"}}\n' >"$work/dev/b/package.json"
(cd "$work/dev" && pnpm install --silent --no-frozen-lockfile)
ask dev-true-in-workspace "$work/dev" red 'sets only, dev or production'

# A forbidden licence in devDependencies alone: a list of one kind would not hold it.
project "$work/devonly" "$mit" "$mit"
printf '{"name":"b","version":"1.0.0","devDependencies":{"semver":"7.6.3"}}\n' >"$work/devonly/b/package.json"
(cd "$work/devonly" && pnpm install --silent --no-frozen-lockfile)
ask bad-licence-in-dev-dependencies "$work/devonly" red 'licence ISC: semver'

project "$work/hook" "$mit" '"semver":"7.6.3"'
printf 'module.exports = { hooks: { updateConfig: (c) => { process.stderr.write("PNPMFILE RAN\\n"); return c } } }\n' >"$work/hook/.pnpmfile.cjs"
ask pnpmfile-kept-out "$work/hook" red 'licence ISC: semver'
grep -q 'PNPMFILE RAN' <<<"$said" && { echo 'TRIAL pnpmfile-kept-out: WRONG, the hook ran'; bad=1; }

# A workspace file written as one mapping in braces, which the script's look for "only" does not find.
project "$work/braces" "$mit" '"semver":"7.6.3"'
printf '{packages: [a, b], only: dev}\n' >"$work/braces/pnpm-workspace.yaml"
# pnpm 11 narrows the list by "only", so the policy misses the package; pnpm 12 lists it and sees its licence.
case $(pnpm --version) in
11.*) only_dev='declares semver, which the list does not hold' only_prod='declares semver, which the list does not hold' ;;
*) only_dev='licence ISC: semver' only_prod='licence ISC: semver' ;;
esac
ask braces-only-dev "$work/braces" red "$only_dev"

project "$work/bracesprod" "$mit" "$mit"
printf '{"name":"b","version":"1.0.0","devDependencies":{"semver":"7.6.3"}}\n' >"$work/bracesprod/b/package.json"
(cd "$work/bracesprod" && pnpm install --silent --no-frozen-lockfile)
printf '{packages: [a, b], only: prod}\n' >"$work/bracesprod/pnpm-workspace.yaml"
ask braces-only-prod "$work/bracesprod" red "$only_prod"

# Many named files: Windows takes about 32,000 characters on a command line.
many() { # many <dir> <count>
  project "$1" "$mit" "$mit"
  for i in $(seq "$2"); do
    mkdir -p "$1/many/p$i"
    echo '{}' >"$1/many/p$i/package.json"
  done
  git -C "$1" add many
}
many "$work/many800" 800
ask many-800 "$work/many800" green
many "$work/many3000" 3000
if [ "${OS:-}" = Windows_NT ]; then
  ask many-3000 "$work/many3000" red 'Argument list too long'
else
  ask many-3000 "$work/many3000" green
fi

exit "$bad"
