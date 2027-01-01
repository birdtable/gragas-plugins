#!/bin/sh
# The command of .github/workflows/release-plan.yml, run by birdtable/ci's ref-against-base.yml at the root of
# its checkout: the digest of each bundle the plugins named would release, printed on the runners, with a token
# that only reads. It takes no argument. The plugins are the dispatch's input, read here from the run's event
# file, so that what a person typed is never part of a command's text; gate/release-tags.sh refuses a name that
# is no folder under plugins/. The checkout holds one commit and gate/export.sh refuses a shallow clone, so the
# history is fetched first. The table of the run is what follows the marker line.
#
# Each refusal is one line on stderr that begins "release-plan:" and exits 1.
set -eu
red() { echo "release-plan: $*" >&2; exit 1; }
[ $# -eq 0 ] || red "usage: sh gate/release-plan-job.sh"
[ -f "${GITHUB_EVENT_PATH:-}" ] || red "there is no event file to name a plugin"
plugin="$(jq -r '.inputs.plugin | strings' "$GITHUB_EVENT_PATH")" || red "the event file could not be read"
[ -n "$plugin" ] || red "the event file names no plugin"
shallow="$(git rev-parse --is-shallow-repository)" || red "this is no clone"
if [ "$shallow" = true ]; then
  git fetch --quiet --unshallow --tags origin || red "the history could not be fetched"
fi
echo "release-plan: the plan follows"
exec sh gate/release-tags.sh --plan-only "$plugin"
