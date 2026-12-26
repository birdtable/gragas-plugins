#!/usr/bin/env bash
# gragas's own repository, checked with the gragas and the rulebook the timing uses: once as it is, then once more
# with golangci-lint's CI line added. No other line is added to its configs. The whole output stays in the log.
# Three checks, two of them judged:
#   first  (judged)      the pinned tree, base $GRAGAS_SHA: must not end 0
#   second (judged)      the line added, base $GRAGAS_SHA: must end 0
#   third  (not judged)  the first one's tree on an empty base: shows what the first one takes as old
# Then golangci-lint's line itself, outside gragas and not judged: check never runs it over the project's code.
# After all of it is printed the run is red where the first check ends 0, or the second does not.
#
# usage, from the repository's root: bash .github/ci/trial/own-repository.sh <full gragas sha> <full rulebook sha>
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "own-repository: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
GRAGAS_SHA=${1:?the full sha of gragas} RULEBOOK_SHA=${2:?the full sha of the rulebook}
. .github/ci/trial/lib.sh
# For now the release holds golangci-lint alone, so that what it says of this repository is read before the other
# tools' plugins are ready. Their rules are listed as hand-written, so nothing here judges them.
left_out="eslint tsc ast-grep markdownlint-cli2"

gragas_and_book
tools

repo=$work/own
fetched "$repo" https://github.com/birdtable/gragas "$GRAGAS_SHA"
git -C "$repo" checkout -q -b trial
machine "$work/home-own" "$repo"
# Its pin names an older release from another source, so it is taken away and the repository is pinned anew. Its
# dependencies are not installed: what needs them says so below.
git -C "$repo" rm -q --ignore-unmatch .gragas/pin.json .gragas/pin-commit .gragas/pin-fingerprint
committed "$repo" "trial: the old pin taken away"
set_up "$repo" --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
  --parts go,ts,cli,code,tests,arch,gates,supply,agents --kinds cli,web-app
place_files "$repo"
[ -f "$repo/.gragas/presets/golangci-lint/.golangci.yml" ] ||
  { echo "::error::golangci-lint's file is not there after init --apply"; exit 1; }
echo "files placed:"
find "$repo/.gragas/presets" -type f
committed "$repo" "trial: pinned"
# The base is the commit main stands on, as for a user who moves to this rulebook: lines that were there before are
# not new. The pin, and later the line, are commits on top of it.
git -C "$repo" branch -f base "$GRAGAS_SHA"
pinned=$(git -C "$repo" rev-parse HEAD)

echo "================ first check (judged): as the repository is, base $GRAGAS_SHA"
first=0
gg "$repo" check >"$work/first.out" 2>&1 || first=$?
cat "$work/first.out"
echo "================ first check ended $first"
[ "$first" != 0 ] ||
  echo "::error::FAULT: check ended 0 for golangci-lint although its line is not in the repository"
gg "$repo" check --json >"$work/first.json" 2>"$work/first.err" || true
cat "$work/first.err"
judged "$work/first.json"
cat "$work/first.json"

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

echo "================ second check (judged): with golangci-lint's line, base $GRAGAS_SHA"
second=0
gg "$repo" check || second=$?
echo "================ second check ended $second"
gg "$repo" check --json >"$work/second.json" 2>"$work/second.err" || true
cat "$work/second.err"
judged "$work/second.json"
cat "$work/second.json"

echo "================ third check (not judged): the first one's tree, on an empty base"
empty=$(git -C "$repo" commit-tree -m empty "$(git -C "$repo" mktree </dev/null)")
git -C "$repo" switch -q -C trial-empty "$(git -C "$repo" commit-tree -p "$empty" -m "trial: pinned" "$pinned^{tree}")"
git -C "$repo" branch -f base "$empty"
third=0
gg "$repo" check --json >"$work/third.json" 2>"$work/third.err" || third=$?
cat "$work/third.err" "$work/third.json"
judged "$work/third.json"
echo "================ third check ended $third, not judged"

echo "================ golangci-lint's line, run as the CI would (not judged)"
# On the tree of the second check, with the network and this job's own Go module cache. gragas's own lint file,
# .golangci.yml in its root, plays no part: the line names the placed file. The two output flags change only how
# the findings are written. 0 is no findings and 1 is findings; anything else, a report that cannot be read, or a
# typecheck finding (the code was not loaded) says that it did not run.
ran=0
if git -C "$repo" switch -q trial; then
  echo "$line"
  # shellcheck disable=SC2086
  (cd "$repo" && $line --output.text.path=stdout --output.json.path="$work/lint.json") >"$work/lint.out" 2>&1 ||
    ran=$?
  cat "$work/lint.out"
  echo "ended $ran"
  if [ "$ran" -le 1 ] && jq -e '[.Issues // [] | .[] | select(.FromLinter == "typecheck")] | length == 0' \
    "$work/lint.json" >/dev/null; then
    echo "---------------- findings by linter"
    jq -r '.Issues // [] | group_by(.FromLinter) | .[] | "\(.[0].FromLinter): \(length)"' "$work/lint.json" || true
    echo "---------------- every finding"
    jq -r '.Issues // [] | .[] | "\(.Pos.Filename):\(.Pos.Line) \(.FromLinter): \(.Text)"' "$work/lint.json" || true
  else
    echo "did not run: its words are above, ended $ran"
  fi
  echo "---------------- as JSON"
  cat "$work/lint.json" || true
  echo
else
  echo "did not run: the tree with the line could not be checked out"
fi

echo "as it is: $first; with golangci-lint's line: $second"
[ "$first" != 0 ] && [ "$second" = 0 ] ||
  { echo "::error::red: the first check must not end 0, and the second must"; exit 1; }
