#!/bin/sh
# sh gate/hatch.sh <argument>...: the hatch tools/hatch.mod pins, run in the caller's folder with its own exit code.
set -eu
hatch="$(sh "$(dirname "$0")/go-tool.sh" hatch)"
exec "$hatch" "$@"
