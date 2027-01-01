package main

const (
	scriptName = "run.sh"
	rulesName  = "dangerfile.js"
)

// script is the start script build writes, which the run line starts; the lock holds it. Danger runs the rule file
// where build puts it, as text: with transpiling off it looks for no Babel or TypeScript of the project. The base is the
// remote's main by its full name, since git takes a tag or a local branch named origin/main before it. Danger reads a
// plain git diff, so an external diff program would hide files from it: the run ends where one changes what git prints.
const script = `set -eu
export DANGER_DISABLE_TRANSPILATION=true
base=$(git merge-base refs/remotes/origin/main HEAD) || { echo 'danger: no merge base with origin/main' >&2; exit 1; }
[ -n "$base" ] || { echo 'danger: no merge base with origin/main' >&2; exit 1; }
as_set=$(git diff --no-color --src-prefix=a/ --dst-prefix=b/ "$base...HEAD")
as_git=$(git diff --no-ext-diff --no-color --src-prefix=a/ --dst-prefix=b/ "$base...HEAD")
[ "$as_set" = "$as_git" ] || { echo 'danger: an external diff program is set, so Danger would not read the change' >&2; exit 1; }
exec node node_modules/danger/distribution/commands/danger.js local --base "$base" --failOnErrors --dangerfile .gragas/presets/danger/dangerfile.js
`
