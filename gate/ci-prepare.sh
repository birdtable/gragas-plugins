#!/bin/sh
# The set-up the shared Go workflow runs before every job that runs this repository's tests (the `prepare`
# setting of test.yml's call, on each system it tests), and the Taskfile's test tasks. A plugin's tool_test.go
# runs the real tool, so its pinned release is placed in .tools/bin first, by the hatch of tools/hatch.mod from
# the tools.yaml row of the plugin's name: by the sha256 of the archive and of the program. A missing program
# is a red test, never a skip.
#   sh gate/ci-prepare.sh [<tool>...]      from the repository's root
# No tool named places the tool of every plugin that has a tool_test.go, and one without a row is refused.
# gate/record names the one tool of the plugin it records.
set -eu
if [ "$#" -eq 0 ]; then
	for test in plugins/*/tool_test.go; do
		[ -e "$test" ] || continue
		plugin=${test%/tool_test.go}
		plugin=${plugin#plugins/}
		grep -qx "  - id: $plugin" tools.yaml || {
			echo "ci-prepare: plugins/$plugin has a tool_test.go and tools.yaml has no row $plugin" >&2
			exit 1
		}
		set -- "$@" "$plugin"
	done
	# hatch given no name would take every row.
	[ "$#" -gt 0 ] || exit 0
fi
platform="$(go env GOOS)/$(go env GOARCH)"
sh gate/hatch.sh tools fetch -C . --pins tools.yaml --bin .tools/bin --platform "$platform" "$@"
