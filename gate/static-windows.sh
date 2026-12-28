#!/bin/sh
# The static checks on Windows, run by the night (nightly.yml, the extra check static-windows):
# go vet and golangci-lint over the whole of every module go.work uses, on the system of the
# runner. It is go-lib's own static script, the one a static job runs, from the checkout of
# birdtable/ci the shared workflow leaves in RUNNER_TEMP. gofmt stays with the Linux job.
set -eu
: "${RUNNER_TEMP:?static-windows: a hosted runner runs this, after the shared workflow checked out go-lib}"
modules=$(go work edit -json | jq -c '[.Use[].DiskPath]')
MODULES=$modules WHOLE=true DOMAIN=all exec bash "$RUNNER_TEMP/birdtable-ci/go-lib/static.sh"
