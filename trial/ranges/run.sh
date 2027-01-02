#!/bin/sh
# A trial's script, not to be merged: sh trial/ranges/run.sh <biome|knip> <version>, from the root of the checkout.
# It writes the built files for the release, then runs them with that release, installed from its lock.
set -eu
tool=$1
version=$2
root=$(pwd)
out="$RUNNER_TEMP/built"
cd "plugins/$tool"
TRIAL_VERSION="$version" TRIAL_OUT="$out" go test -v -count=1 -run '^TestTrialWritesTheBuiltFiles$' .
TRIAL_VERSION="$version" TRIAL_CASES="$out" TRIAL_LOCK="$root/trial/ranges/$tool-$version" go test -v -count=1 ./_npm
