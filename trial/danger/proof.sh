#!/usr/bin/env bash
# A small copy of the public rule book, in which supply.bumps.1 is bound to danger with one bad and one good
# example. gragas prove runs Danger itself over both under its sandbox, so git and Danger's second node have to
# work there. Then gragas writes the project's files, which have to be those the plugin's stored case holds.
set -euo pipefail
. "${GITHUB_WORKSPACE:?}/trial/danger/common.sh"

book_sha=69a4fa3b3eb9aca21c1f6fc2feaf787cac9c8f26
rule=supply.bumps.1

build_gragas
git init -q "$work/book"
git -C "$work/book" fetch -q --depth 1 https://github.com/birdtable/rulebook "$book_sha"
git -C "$work/book" checkout -q --detach FETCH_HEAD

# One settings file, as gragas at the pin takes it: the network block on, and where the pinned Danger will stand.
book=$(cd "$work/book" && pwd -P)
jq -n --arg git "$(command -v git)" --arg root "$book" --arg tool "danger@$DANGER_VERSION" \
	--arg at "$work/tool/node_modules/danger/distribution/commands/danger.js" \
	'{version: 1, programs: {git: $git}, sandbox: "netblock", "tool-paths": {($root): {($tool): $at}}}' >"$work/settings.json"
chmod 600 "$work/settings.json"
export GRAGAS_CONFIG="$work/settings.json"

# The bundle, added to an empty folder first, so that gragas states its digest.
git init -q "$work/added"
cp -R "$root/plugins/danger/1.0.0" "$work/bundle"
(cd "$work/added" && "$work/gragas" plugin add "$work/bundle" --apply)

cd "$work/book"
# The small book: danger alone in the lock, every other bound tool hand-written, as gate/load.sh does it.
printf '%s\n' '{"description":"Judges what a change does against its base by rules in a file.","hand_written_presets":false,"tool_id":"danger"}' \
	>>rulebook/tools.jsonl
others=$(find rulebook -type f -path '*/rules/*.jsonl' -exec cat {} + | jq -s -c \
	'[.[] | select(.status == "active" or .status == "trial") | .bindings[]?.tool] | unique - ["danger"]')
rm -rf plugins
cp -R "$work/added/plugins" plugins
jq -c --argjson others "$others" '.hand_written_presets = (.tool_id | IN($others[]))' rulebook/tools.jsonl >"$work/tools.jsonl"
cp "$work/tools.jsonl" rulebook/tools.jsonl
jq '.presets_in_tree = true' rulebook/rulebook.json >"$work/identity.json"
cp "$work/identity.json" rulebook/rulebook.json
sh "$root/gate/load-marks.sh" "$work/book"

file=rulebook/base/supply/rules/bumps.jsonl
jq -c --arg id "$rule" 'if .id == $id then . + {
	pairs: [{number: 1, target: "config"}],
	bindings: [{tool: "danger", target: "config", entry: $id, severity: "error", rung: 3, run_point: "push",
		pair: 1, pair_path: "package.json"}]} else . end' "$file" >"$work/bumps.jsonl"
cp "$work/bumps.jsonl" "$file"
pair=rulebook/pairs/$rule/1
mkdir -p "$pair"
printf '%s\n' '{"dependencies":{"a":"1.0.0","b":"1.0.0"}}' '---' '{"dependencies":{"a":"1.1.0","b":"1.1.0"}}' >"$pair/bad.json"
printf '%s\n' '{"dependencies":{"a":"1.0.0","b":"1.0.0"}}' '---' '{"dependencies":{"a":"1.1.0","b":"1.0.0"}}' >"$pair/good.json"

"$work/gragas" validate

# Danger and node stand outside the checkout, as a pinned program has to; the packages stand in it too, since a
# proof is keyed by them.
install_danger "$work/tool"
mkdir -p node_modules "$work/bin"
cp -R "$work/tool/node_modules/." node_modules/
install -m 755 "$(node -p process.execPath)" "$work/bin/node"
export PATH="$work/bin:$PATH"

while read -r name version digest; do
	echo "approve $name@$version $digest"
	"$work/gragas" plugin approve "$name@$version" --digest "$digest" --apply </dev/null
done < <(jq -r '.plugins[] | "\(.name) \(.version) \(.digest)"' plugins/lock.json)

code=0
"$work/gragas" prove "$rule" --level sandboxed --apply --json >"$work/prove.json" || code=$?
cat "$work/prove.json"
echo
echo "TRIAL gragas prove ended $code"
grid=rulebook/proof/grid.json
[ -s "$grid" ] || fail "no grid was written"
jq -r '.cells[] | select(.tool == "danger") | "TRIAL cell \(.binding) \(.tool_version) \(.result) \(.reason // "")"' "$grid"
jq -e --arg p "$rule#" '[.cells[] | select(.tool == "danger" and (.binding | startswith($p)))]
	| length == 1 and .[0].result == "pass"' "$grid" >/dev/null || fail "$rule is not proven under danger"

"$work/gragas" preset --apply
answer=$root/plugins/danger/1.0.0/testdata/cases/6-build/response.json
for name in run.sh dangerfile.js; do
	jq -j --arg n "$name" '.ok.files[] | select(.path == $n) | .text' "$answer" >"$work/stored"
	diff "$work/stored" "presets/danger/$name" || fail "gragas writes another $name than the stored build answer holds"
done
echo "TRIAL gragas writes the run.sh and dangerfile.js the script job runs"
