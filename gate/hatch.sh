#!/bin/sh
# sh gate/hatch.sh <argument>...: the hatch tools/hatch.mod pins, run in the caller's folder with its own exit code.
# hatch leak builds the base ref's gitleaks with the go on the path. It sets GOWORK and GOFLAGS for that build itself and
# leaves GOTOOLCHAIN to its caller, so the pinned one is handed down.
set -eu
hatch="$(sh "$(dirname "$0")/go-tool.sh" hatch)"
go_pin="$(cd "$(dirname "$0")/.." && sh gate/read-pins.sh GOTOOLCHAIN)"
exec env GOTOOLCHAIN="$go_pin" "$hatch" "$@"
