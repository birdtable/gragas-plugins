#!/usr/bin/env bash
# How long each plugin call of `gragas release` takes: three releases with all five plugins, then one with
# ast-grep's alone. The gragas of this job alone is not the release's own build: it says each call, and one call may
# run five minutes, so that a slow one is timed and not cut. It is red where a release fails, where one says no call
# of ast-grep, or where any call takes more than half the product's limit of 30 seconds. The last line names the
# slowest call: plugin, operation, time.
#
# usage, from the repository's root: bash .github/ci/trial/measure.sh <full gragas sha> <full rulebook sha>
# PLUGIN_SHAS, "name=sha" pairs, takes those plugins from those commits of this repository.
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "measure: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
GRAGAS_SHA=${1:?the full sha of gragas} RULEBOOK_SHA=${2:?the full sha of the rulebook}
for pair in ${PLUGIN_SHAS:-}; do
  name=${pair%%=*} sha=${pair#*=}
  [[ $name =~ ^[a-z0-9-]+$ && $sha =~ ^[0-9a-f]{40}$ ]] || { echo "::error::PLUGIN_SHAS: $pair is no name=full sha"; exit 2; }
  git fetch -q --depth 1 https://github.com/birdtable/gragas-plugins "$sha"
  rm -rf "plugins/$name"
  git checkout -q "$sha" -- "plugins/$name"
done
. .github/ci/trial/lib.sh
. .github/ci/trial/proof.sh
mark_ms=15000

eval "$(declare -f build | sed '1s/^build/release_build/')"
# build <out>: the release's build, with the line that says each call and a call limit of five minutes.
build() {
  sed -i 's|^\(\s*\)defer s.mu.Unlock()$|&\n\1println("call-time", name, string(op), took.Nanoseconds())|' \
    "$work/source/cmd/gragas/call_report.go"
  grep -q 'println("call-time"' "$work/source/cmd/gragas/call_report.go" ||
    { echo "::error::the call line was not added"; exit 1; }
  release_build "$1" "-X main.callLimit=5m -X main.callReport=$work/slowest"
}

eval "$(declare -f in_env | sed '1s/^in_env/plain_in_env/')"
# in_env: as in lib.sh; before the release that gragas_and_book makes, the same release is made $times times into
# folders of their own, and what each says is kept.
in_env() {
  if [ "${4:-}" = release ] && [ "${5:-}" = --releases ]; then
    local i out code
    for ((i = 1; i <= times; i++)); do
      out=$measured/$label-$i
      mkdir -p "$out/releases" "$out/checkers"
      code=0
      plain_in_env "$1" "$2" "$3" release --releases "$out/releases" --checkers "$out/checkers" --apply \
        </dev/null >"$out.log" 2>&1 || code=$?
      echo "================ release $label $i ended $code"
      cat "$out.log"
      [ "$code" = 0 ] || { echo "::error::release $label $i ended $code"; red=1; }
    done
  fi
  plain_in_env "$@"
}

measured=$work/measured red=0
mkdir -p "$measured"
left_out="" label=all times=3
gragas_and_book
[ "${#moved[@]}" = 5 ] || { echo "::error::the release holds ${moved[*]}, not the five plugins"; exit 1; }

work=$(mktemp -d "${RUNNER_TEMP:?}/trial.XXXXXX")
left_out="golangci-lint eslint tsc markdownlint-cli2" label=ast-grep-alone times=1
gragas_and_book
[ "${moved[*]}" = ast-grep ] || { echo "::error::the release holds ${moved[*]}, not ast-grep alone"; exit 1; }

echo "================ each call"
logs=("$measured"/*.log)
[ "${#logs[@]}" = 4 ] || { echo "::error::${#logs[@]} releases were measured, not 4"; red=1; }
for log in "${logs[@]}"; do
  echo "---------------- $(basename "$log" .log)"
  calls "$log"
  calls_within "$log" "$mark_ms" || { echo "::error::red: $(basename "$log" .log): see above"; red=1; }
done
slowest "${logs[@]}"
exit "$red"
