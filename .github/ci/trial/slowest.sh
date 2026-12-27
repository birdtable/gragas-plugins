#!/usr/bin/env bash
# The slowest check of all runners, each runner's own slowest given as an argument. Red over 60 s or where a runner
# gave none. Over 38 s it is said, and the run is repeated elsewhere.
#
# usage: bash .github/ci/trial/slowest.sh <ms>...
set -euo pipefail
slowest=0
for ms in "$@"; do
  [[ $ms =~ ^[0-9]+$ ]] || { echo "::error::a runner gave no time: '$*'"; exit 1; }
  [ "$ms" -le "$slowest" ] || slowest=$ms
done
[ "$#" -gt 0 ] || { echo "::error::no runner gave a time"; exit 1; }
echo "slowest check of all runners: $slowest ms; the line is 38000 ms, the mark 60000 ms (each runner's slowest: $*)"
[ "$slowest" -le 38000 ] || echo "::warning::over the line: $slowest ms over 38000 ms; to be repeated elsewhere"
[ "$slowest" -le 60000 ] || { echo "::error::over the mark: $slowest ms over 60000 ms"; exit 1; }
