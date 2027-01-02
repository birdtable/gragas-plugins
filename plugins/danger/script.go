package main

import (
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	scriptName = "run.sh"
	rulesName  = "dangerfile.js"
)

// rulesHead begins the script's first line, which names the rules that are on and their levels: gragas reads what a
// project has set from the file the manifest's setting names, and that is the script.
const rulesHead = "# danger rules:"

// script is the start script build writes: the line of rules, and its body.
func script(rules map[string]ruleSetting) string {
	line := rulesHead
	for _, id := range slices.Sorted(maps.Keys(rules)) {
		line += " " + id + "=" + string(rules[id].Level)
	}
	return line + "\n" + scriptBody
}

// scriptRules are the rules a start script names, read only where its body is the one build writes: an edited script
// may run no rule at all.
func scriptRules(at, path, text string) (map[string]ruleSetting, error) {
	line, body, _ := strings.Cut(text, "\n")
	named, ok := strings.CutPrefix(line, rulesHead)
	out := map[string]ruleSetting{}
	for _, word := range strings.Fields(named) {
		id, level, _ := strings.Cut(word, "=")
		out[id] = ruleSetting{Level: wire.Severity(level)}
	}
	if !ok || body != scriptBody || len(out) == 0 {
		return nil, plugin.Unreadablef(at, "%s is not the start script build writes", path)
	}
	return out, nil
}

// scriptBody is the project's run, which the run line starts; the lock holds it. Danger runs the rule file
// where build puts it, as text: with DANGER_DISABLE_TRANSPILATION it looks for no Babel or TypeScript of the project
// (checkForNodeModules in source/runner/runners/utils/transpiler.ts of Danger 14.2.2 returns first). The base is the
// remote's main by its full name, since git takes a tag or a local branch named origin/main before it. Danger reads a
// plain git diff, so an external diff program or a text converter can hide files from it: the run ends where one changes what git prints.
const scriptBody = `set -eu
export DANGER_DISABLE_TRANSPILATION=true
base=$(git merge-base refs/remotes/origin/main HEAD) || { echo 'danger: no merge base with origin/main' >&2; exit 1; }
[ -n "$base" ] || { echo 'danger: no merge base with origin/main' >&2; exit 1; }
as_set=$(git diff --no-color --src-prefix=a/ --dst-prefix=b/ "$base...HEAD")
as_git=$(git diff --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ "$base...HEAD")
[ "$as_set" = "$as_git" ] || { echo 'danger: an external diff program or a text converter changes what git diff prints, so Danger would not read the change' >&2; exit 1; }
exec node node_modules/danger/distribution/commands/danger.js local --base "$base" --failOnErrors --dangerfile .gragas/presets/danger/dangerfile.js
`
