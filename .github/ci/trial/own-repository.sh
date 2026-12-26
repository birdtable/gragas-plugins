#!/usr/bin/env bash
# gragas's own repository, checked with the gragas and the rulebook the timing uses: once as it is, then once more
# with golangci-lint's CI line added. No other line is added to its configs. The whole output stays in the log. Both
# end codes are findings: the run is red only where a step before a check fails.
#
# usage, from the repository's root: bash .github/ci/trial/own-repository.sh <full gragas sha> <full rulebook sha>
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "own-repository: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
GRAGAS_SHA=${1:?the full sha of gragas} RULEBOOK_SHA=${2:?the full sha of the rulebook}
. .github/ci/trial/lib.sh

gragas_and_book
tools

repo=$work/own
fetched "$repo" https://github.com/birdtable/gragas "$GRAGAS_SHA"
git -C "$repo" checkout -q -b trial
machine "$work/home-own" "$repo"
# Its pin names an older release from another source, so it is taken away and the repository is pinned anew. Its
# dependencies are not installed: what needs them says so below.
git -C "$repo" rm -q .gragas/pin.json .gragas/pin-commit
committed "$repo" "trial: the old pin taken away"
gg "$repo" init --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
  --parts go,ts,cli,code,tests,arch,gates,supply,agents --kinds cli,web-app --apply
gg "$repo" fetch --apply
approve_lock "$repo"
place_files "$repo"
[ -f "$repo/.gragas/presets/golangci-lint/.golangci.yml" ] ||
  { echo "::error::golangci-lint's file is not there after preset --apply"; exit 1; }
echo "files placed:"
find "$repo/.gragas/presets" -type f
committed "$repo" "trial: pinned"
git -C "$repo" branch -f base

echo "================ check, as the repository is"
first=0
gg "$repo" check >"$work/first.out" 2>&1 || first=$?
cat "$work/first.out"
echo "================ first check ended $first"
[ "$first" != 0 ] ||
  echo "::error::FAULT: check ended 0 for golangci-lint although its line is not in the repository"
gg "$repo" check --json >"$work/first.json" 2>&1 || true

# The line as gragas prints it; the plugin's own where check printed none.
line=$(cat "$work/preset.out" "$work/first.out" "$work/first.json" |
  grep -oE 'golangci-lint run --config [A-Za-z0-9._/-]+' | sed -n 1p) || line=""
if [ -z "$line" ]; then
  line=$(jq -er .wiring.run_line "$work/bundles/golangci-lint"/*/plugin.json)
  echo "gragas printed no golangci-lint line, so the plugin's own is used"
fi
# A step of the CI, directly after the step that runs check, in a file of its own.
mkdir -p "$repo/.github/workflows"
printf 'on:\n  pull_request:\njobs:\n  trial:\n    runs-on: ubuntu-latest\n    steps:\n      - run: %s\n      - run: %s\n' \
  'gragas check' "$line" >"$repo/.github/workflows/trial-line.yml"
committed "$repo" "trial: golangci-lint's line"
echo "added: $line"

echo "================ check, with golangci-lint's line"
second=0
gg "$repo" check || second=$?
echo "================ second check ended $second"
echo "as it is: $first; with golangci-lint's line: $second"
