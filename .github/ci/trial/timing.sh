#!/usr/bin/env bash
# All five served tools, their plugins as PLUGIN_SHAS names them, and a Go module and a README beside the
# TypeScript, so that each tool has something to read.
# How long `gragas check` of a new TypeScript project takes, plugins run by the interpreter, under the product's own
# call limit. Three projects, each with its own home, the first check of each timed. A time counts only beside end
# code 0, and every run prints what check did not check. A fourth project gives the time by plugin and by call,
# with a build of its own that says each call, so that the three are the release's own build.
#
# Each runner prints its processor and the time of one fixed piece of work beside its times.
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
left_out=""
with_go=1
served='["golangci-lint","eslint","tsc","ast-grep","markdownlint-cli2"]'

mac_go
take_plugins
gragas_and_book
same_modules
tools

# The runner's own speed: its processor, and one fixed piece of work, the same on every runner and on one core.
if [ "$(uname -s)" = Darwin ]; then
  processor="$(sysctl -n machdep.cpu.brand_string) x $(sysctl -n hw.ncpu)"
else
  processor="$(sed -n 's/^model name[^:]*: //p' /proc/cpuinfo | sed -n 1p) x $(nproc)"
fi
began=$(now_ms)
head -c 1073741824 /dev/zero | sha256sum >/dev/null
fixed_ms=$(($(now_ms) - began))
echo "runner ${RUNNER_LEG:?}: $processor; fixed work (sha256 of 1 GiB): $fixed_ms ms"

times=() codes=() unread=0
for i in 1 2 3; do
  echo "================ run $i"
  project "$work/p$i"
  code=0
  began=$(now_ms)
  gg "$work/p$i" check >"$work/check.out" 2>&1 || code=$?
  ms=$(($(now_ms) - began))
  cat "$work/check.out"
  echo "run $i: $ms ms, check ended $code"
  times+=("$ms") codes+=("$code")
  if ! not_checked "$work/p$i" "$served"; then
    echo "::error::run $i: one of the five tools was not checked, or what was not checked can't be read"
    unread=1
  fi
done

echo "================ by plugin and by call (a fourth project, a build that says each call)"
calls_go=$work/source/internal/host/plugin/call.go
cp .github/ci/trial/sizes.go.txt "$work/source/internal/host/plugin/trial_call.go"
perl -pi -e 's|^(\s*)(return timed\(o\.host\.cfg\.Clock,)|$1defer trialCall(o.manifest.Name, string(op), req)()\n$1$2|' "$calls_go"
[ "$(grep -c 'defer trialCall(' "$calls_go")" = 1 ] || { echo "::error::the call line was not added"; exit 1; }
project "$work/p4"
build "$work/gragas-calls"
gragas=$work/gragas-calls
code=0
gg "$work/p4" check >"$work/calls.out" 2>&1 || code=$?
echo "check ended $code"
awk '$1 == "call-time" { n++; if (!first) first = $5
    printf "call %d: %s %s %.0f ms, from %.0f to %.0f ms, request %d bytes sha256 %s\n", n, $2, $3, $4 / 1e6, ($5 - first) / 1e6, ($6 - first) / 1e6, $7, $8; total += $4; by[$2 " " $3] += $4 }
  { if ($1 == "call-time") count[$2 " " $3]++ }
  END { for (k in by) printf "plugin and operation: %s %.0f ms in %d calls\n", k, by[k] / 1e6, count[k]
        printf "%d plugin calls, %.0f ms in all\n", n, total / 1e6 }' "$work/calls.out"

sum=$(awk '$1 == "call-time" { total += $4 } END { printf "%.0f", total / 1e6 }' "$work/calls.out")
slowest_calls=$(awk '$1 == "call-time" { printf "%.0f %s %s\n", $4 / 1e6, $2, $3 }' "$work/calls.out" | sort -rn |
  awk 'NR <= 5 { printf "%s%s %s %s ms", (NR > 1 ? ", " : ""), $2, $3, $1 }')

echo "================ result, mark $mark_ms ms"
slowest=0 bad=0
for i in 0 1 2; do
  echo "run $((i + 1)): ${times[i]} ms, check ended ${codes[i]}"
  if [ "${codes[i]}" != 0 ]; then bad=1; fi
  if [ "${times[i]}" -gt "$slowest" ]; then slowest=${times[i]}; fi
done
reasons=()
[ "$bad" = 0 ] || reasons+=("a run did not end 0")
[ "$unread" = 0 ] || reasons+=("a run did not check all five tools")
[ "$slowest" -le "$mark_ms" ] || reasons+=("over the mark")
echo "not in this figure: the tools listed above as not checked"
echo "runner $RUNNER_LEG: $processor, fixed work $fixed_ms ms; total (slowest of three checks) $slowest ms (${times[*]}); plugin calls of a fourth check $sum ms; five slowest: $slowest_calls"
# For the job that takes the slowest of all runners.
echo "slowest_$RUNNER_LEG=$slowest" >>"${GITHUB_OUTPUT:-/dev/null}"
# Said on its own, whatever else is red.
[ "$slowest" -le "$mark_ms" ] || echo "::error::over the mark: runner $RUNNER_LEG, $slowest ms over $mark_ms ms"
last="slowest of three checks: $slowest ms, $([ "$slowest" -le "$mark_ms" ] && echo within || echo OVER) the mark of $mark_ms ms"
if [ "${#reasons[@]}" != 0 ]; then
  echo "::error::red: $(printf '%s; ' "${reasons[@]}")$last"
  exit 1
fi
echo "$last"
