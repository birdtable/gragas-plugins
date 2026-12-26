#!/usr/bin/env bash
# gragas's own repository, checked once with the gragas and the rulebook the timing uses. The whole output stays
# in the log; red where check does not end 0.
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
committed "$repo" "trial: pinned"
git -C "$repo" branch -f base

echo "================ check"
code=0
gg "$repo" check || code=$?
echo "================ check ended $code"
exit "$code"
