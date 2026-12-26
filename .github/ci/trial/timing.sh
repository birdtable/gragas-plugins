#!/usr/bin/env bash
# How long `gragas check` of a new TypeScript project takes, plugins run by the interpreter, under the product's own
# call limit. Three projects, each with its own home, the first check of each timed. A time counts only beside end
# code 0, and every run prints what check did not check. A fourth project gives the time by plugin and by call,
# with a build of its own that says each call, so that the three are the release's own build.
#
# usage, from the repository's root: bash .github/ci/trial/timing.sh <full gragas sha> <full rulebook sha>
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
  echo "timing: refused: this approves plugins, so it runs on a GitHub-hosted runner alone" >&2
  exit 2
fi
set -euo pipefail
GRAGAS_SHA=${1:?the full sha of gragas} RULEBOOK_SHA=${2:?the full sha of the rulebook}
. .github/ci/trial/lib.sh
mark_ms=60000

gragas_and_book
tools

# project <folder>: a new TypeScript project set up as its pages say, committed, marked as base.
project() {
  local folder=$1 line
  mkdir -p "$folder/src" "$folder/.github/workflows"
  git -C "$folder" init -q -b main
  printf 'node_modules/\n' >"$folder/.gitignore"
  echo '{"name":"trial","private":true,"type":"module"}' >"$folder/package.json"
  echo 'export const answer = 42;' >"$folder/src/answer.ts"
  committed "$folder" empty
  machine "$work/home-$(basename "$folder")" "$folder"
  gg "$folder" init --kind project --rulebook gragas-rules --from "$from" --version "$version_made" \
    --parts ts --kinds cli --apply
  gg "$folder" fetch --apply
  local globals
  globals=$(jq -er '.packages["node_modules/globals"].version' "$work/book/.github/ci/pairs-tools/package-lock.json")
  (cd "$folder" && npm install --silent --ignore-scripts --no-audit --no-fund --save-dev --save-exact \
    --legacy-peer-deps "gragas-rules@git+file://$from#v$version_made" "${packages[@]}" "globals@$globals")
  approve_lock "$folder"
  # The ESLint page's own config, and a tsconfig that extends the preset.
  awk '/^```js$/ { block = 1; text = ""; next }
    /^```$/ { if (block && text ~ /import rulebook from/) { printf "%s", text; exit } block = 0; next }
    block { text = text $0 "\n" }' "$work/book/docs/tools/eslint.md" >"$folder/eslint.config.js"
  [ -s "$folder/eslint.config.js" ] || { echo "::error::no config on the ESLint page"; return 1; }
  echo '{"extends":"gragas-rules/presets/tsc/tsconfig.json","include":["src"]}' >"$folder/tsconfig.json"
  {
    printf 'on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n'
    printf '      - run: %s\n' "$approval" 'gragas check'
    for name in eslint tsc; do
      line=$(jq -r '.wiring.run_line // ""' "$work/bundles/$name"/*/plugin.json)
      [ -z "$line" ] || printf '      - run: %s\n' "$line"
    done
  } >"$folder/.github/workflows/ci.yml"
  committed "$folder" good
  git -C "$folder" branch -f base
}

# not_checked <folder>: what check says it did not check, by tool and in full.
not_checked() {
  local code=0
  gg "$1" check --json >"$work/check.json" 2>"$work/check.err" || code=$?
  cat "$work/check.err"
  echo "check --json ended $code"
  echo "not checked: $(jq -r '.not_checked | length' "$work/check.json") entries, of the tools: $(jq -r \
    '[.not_checked[].tool // "(none)"] | unique | join(" ")' "$work/check.json")"
  jq -c '.not_checked[]' "$work/check.json"
  echo "findings: $(jq -r '.findings // [] | length' "$work/check.json")"
}

times=() codes=()
for i in 1 2 3; do
  echo "================ run $i"
  project "$work/p$i"
  code=0
  began=$(date +%s%N)
  gg "$work/p$i" check >"$work/check.out" 2>&1 || code=$?
  ms=$((($(date +%s%N) - began) / 1000000))
  cat "$work/check.out"
  echo "run $i: $ms ms, check ended $code"
  times+=("$ms") codes+=("$code")
  not_checked "$work/p$i" || echo "::warning::check --json gave no JSON to read"
done

echo "================ by plugin and by call (a fourth project, a build that says each call)"
sed -i 's|^\(\s*\)defer s.mu.Unlock()$|&\n\1println("call-time", name, string(op), took.Nanoseconds())|' \
  "$work/source/cmd/gragas/call_report.go"
grep -q 'println("call-time"' "$work/source/cmd/gragas/call_report.go" || { echo "::error::the call line was not added"; exit 1; }
project "$work/p4"
build "$work/gragas-calls" "-X main.callReport=$work/slowest"
gragas=$work/gragas-calls
code=0
gg "$work/p4" check >"$work/calls.out" 2>&1 || code=$?
echo "check ended $code"
awk '$1 == "call-time" { n++; printf "call %d: %s %s %.0f ms\n", n, $2, $3, $4 / 1e6; total += $4; by[$2 " " $3] += $4 }
  END { for (k in by) printf "plugin and operation: %s %.0f ms\n", k, by[k] / 1e6
        printf "%d plugin calls, %.0f ms in all\n", n, total / 1e6 }' "$work/calls.out"

echo "================ result, mark $mark_ms ms"
slowest=0 bad=0
for i in 0 1 2; do
  echo "run $((i + 1)): ${times[i]} ms, check ended ${codes[i]}"
  if [ "${codes[i]}" != 0 ]; then bad=1; fi
  if [ "${times[i]}" -gt "$slowest" ]; then slowest=${times[i]}; fi
done
if [ "$bad" = 1 ]; then
  echo "::error::a run did not end 0, so no figure counts"
  exit 1
fi
echo "slowest: $slowest ms, $([ "$slowest" -le "$mark_ms" ] && echo within || echo OVER) the mark"
echo "not in this figure: the tools listed above as not checked"
