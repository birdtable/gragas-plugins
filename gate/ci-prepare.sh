#!/bin/sh
# The set-up the shared Go workflow runs before every job that runs this repository's tests (the `prepare`
# setting of test.yml's call, on each system it tests). The ast-grep and golangci-lint plugins' tests run the real
# tools, so the pinned releases are placed in .tools/bin first, by the hatch of gate/pins.conf from tools.yaml's row: by
# the sha256 of the archive and of the program. A missing program is a red test, never a skip.
#   sh gate/ci-prepare.sh [<tool>...]      from the repository's root; no tool named places both
# gate/record names the one tool of the plugin it records.
set -eu
pin=$(sh gate/read-pins.sh HATCH_PIN)
platform="$(go env GOOS)/$(go env GOARCH)"
[ "$#" -gt 0 ] || set -- ast-grep golangci-lint
env GOWORK=off GOFLAGS=-mod=mod GOPRIVATE=github.com/birdtable go run "github.com/birdtable/hatch/cmd/hatch@$pin" tools fetch -C . --pins tools.yaml --bin .tools/bin --platform "$platform" "$@"
