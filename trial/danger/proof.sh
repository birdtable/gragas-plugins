#!/usr/bin/env bash
# proof.sh isolated|external|netblock
# A small copy of the public rule book, in which supply.bumps.1 is bound to danger with one bad and one good
# example. gragas prove makes each example's repository with git and runs Danger itself over it.
#   isolated  no network block: the bad example is red and the good one green, with neither TypeScript nor Babel
#             beside Danger, with TypeScript, and with Babel. Then gragas writes the project's files, which have to
#             be those the plugin's stored case holds.
#   external  the machine's git config names another diff program: no example may count as judged.
#   netblock  behind the network block, with git beside node and no machine config: says what works there.
set -euo pipefail
. "${GITHUB_WORKSPACE:?}/trial/danger/common.sh"

mode=${1:?isolated, external or netblock}
case $mode in
isolated | external) level=isolated sandbox='' ;;
netblock) level=sandboxed sandbox=netblock ;;
*) fail "no mode $mode" ;;
esac

book_sha=69a4fa3b3eb9aca21c1f6fc2feaf787cac9c8f26
rule=supply.bumps.1

build_gragas
git init -q "$work/book"
git -C "$work/book" fetch -q --depth 1 https://github.com/birdtable/rulebook "$book_sha"
git -C "$work/book" checkout -q --detach FETCH_HEAD

# The git the plugin's steps run. Behind the block it has to stand in a folder the Danger step is given, so it is a
# copy beside node, first on PATH, where Danger's own calls find it too.
mkdir -p "$work/bin"
git_at=$(command -v git)
if [ "$mode" = netblock ]; then
	install -m 755 "$git_at" "$work/bin/git"
	git_at=$work/bin/git
fi
git_version=$("$git_at" --version | sed -E 's/^git version ([0-9]+\.[0-9]+\.[0-9]+).*/\1/')

# One settings file, as gragas at the pin takes it: where the pinned Danger and git will stand, and the network
# block where this mode has it.
book=$(cd "$work/book" && pwd -P)
jq -n --arg git "$(command -v git)" --arg root "$book" --arg sandbox "$sandbox" \
	--arg danger "danger@$DANGER_VERSION" --arg danger_at "$work/tool/node_modules/danger/distribution/commands/danger.js" \
	--arg tool "git@$git_version" --arg tool_at "$git_at" \
	'{version: 1, programs: {git: $git}, "tool-paths": {($root): {($danger): $danger_at, ($tool): $tool_at}}}
	+ (if $sandbox == "" then {} else {sandbox: $sandbox} end)' >"$work/settings.json"
chmod 600 "$work/settings.json"
export GRAGAS_CONFIG="$work/settings.json"

# The bundle, added to an empty folder first, so that gragas states its digest.
git init -q "$work/added"
mkdir -p "$work/bundle/danger"
cp -R "$root/plugins/danger/1.0.0" "$work/bundle/danger/1.0.0"
(cd "$work/added" && "$work/gragas" plugin add "$work/bundle/danger/1.0.0" --apply)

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
base='{"dependencies":{"a":"1.0.0","b":"1.0.0"}}'
two_bumps='{"dependencies":{"a":"1.1.0","b":"1.1.0"}}'
one_bump='{"dependencies":{"a":"1.1.0","b":"1.0.0"}}'
# examples <bad example's change> <good example's change>
examples() {
	printf '%s\n' "$base" '---' "$1" >"$pair/bad.json"
	printf '%s\n' "$base" '---' "$2" >"$pair/good.json"
}
examples "$two_bumps" "$one_bump"

"$work/gragas" validate

# Danger and node stand outside the checkout, as a pinned program has to; the packages stand in it too, since a
# proof is keyed by them.
# packages [package]...: Danger and the packages named, beside it and in the checkout.
packages() {
	rm -rf "$work/tool" node_modules &&
		install_danger "$work/tool" "$@" &&
		mkdir -p node_modules &&
		cp -R "$work/tool/node_modules/." node_modules/
}
# finds <package>: Danger's own files find the package.
finds() {
	(cd "$work/tool/node_modules/danger/distribution" && node -e 'require.resolve(process.argv[1])' "$1" 2>/dev/null)
}
packages
own_node

while read -r name version digest; do
	echo "approve $name@$version $digest"
	"$work/gragas" plugin approve "$name@$version" --digest "$digest" --apply </dev/null
done < <(jq -r '.plugins[] | "\(.name) \(.version) \(.digest)"' plugins/lock.json)

case $mode in
external) printf '[diff]\n\texternal = true\n' | sudo tee -a /etc/gitconfig >/dev/null ;;
netblock) sudo rm -f /etc/gitconfig ;;
esac
echo "TRIAL mode $mode, git $git_version at $git_at"

grid=rulebook/proof/grid.json
[ ! -e "$grid" ] || cp "$grid" "$work/grid.before"
# prove <name>: one run of the rule at the mode's level; its answer in $work/prove.json and the danger cell in the
# grid, which is first put back as the book had it, so that no run reads an earlier one's cell.
prove() {
	local code=0
	if [ -e "$work/grid.before" ]; then cp "$work/grid.before" "$grid"; else rm -f "$grid"; fi
	"$work/gragas" prove "$rule" --level "$level" --apply --json >"$work/prove.json" 2>"$work/prove.err" || code=$?
	cat "$work/prove.json" "$work/prove.err"
	echo
	echo "TRIAL gragas prove ended $code"
	if [ ! -s "$grid" ]; then
		fault "$1: no grid was written"
		return 1
	fi
	jq -r '.cells[] | select(.tool == "danger") | "TRIAL cell \(.binding) \(.tool_version) \(.result) \(.reason // "")"' "$grid"
}
# cell_is <result> [reason]: the one danger cell of the rule holds it.
cell_is() {
	jq -e --arg p "$rule#" --arg result "$1" --arg reason "${2:-}" \
		'[.cells[] | select(.tool == "danger" and (.binding | startswith($p)))]
		| length == 1 and .[0].result == $result and (.[0].reason // "") == $reason' "$grid" >/dev/null
}

if [ "$mode" = external ]; then
	# A proof stops at the first example it cannot count, which is the good side. So the two changes are swapped and
	# run again, and each change has then been the one that was not counted.
	for turn in first swapped; do
		[ "$turn" = first ] || examples "$one_bump" "$two_bumps"
		prove "$turn" || continue
		cell_is "not run" "tool failed" || fault "$turn: an example counted as judged"
		grep -q -F "did not run over the examples" "$work/prove.json" "$work/prove.err" ||
			fault "$turn: the answer does not say the tool did not run"
	done
	finish
	exit 0
fi

# sample <name>: the two examples, judged as wanted with the packages that stand now.
sample() {
	prove "$1" || return 0
	cell_is pass || fault "$1: $rule is not proven under danger"
}
if [ "$mode" = netblock ]; then
	sample netblock
	finish
	exit 0
fi

if finds typescript || finds @babel/core; then
	fault "the sample with neither package: Danger finds one, so it did not run"
else
	sample "neither package"
fi
for extra in typescript @babel/core; do
	if packages "$extra" && finds "$extra"; then
		sample "with $extra"
	else
		fault "the sample with $extra did not run: the package did not install"
	fi
done

# The same pair at web/package.json, with Babel still installed and a .babelrc that is no JSON in the account's home,
# above gragas's run folder: no package.json stands at the run's top, and Babel must not go on up to that file.
case ${XDG_CACHE_HOME:-$HOME/.cache}/ in
"$HOME"/*)
	if finds @babel/core && [ ! -e "$HOME/.babelrc" ]; then
		jq -c --arg id "$rule" 'if .id == $id then .bindings[0].pair_path = "web/package.json" else . end' "$file" >"$work/web.jsonl"
		cp "$work/web.jsonl" "$file"
		echo 'no JSON' >"$HOME/.babelrc"
		sample "web/package.json with @babel/core"
		rm "$HOME/.babelrc"
		cp "$work/bumps.jsonl" "$file"
	else
		fault "the sample at web/package.json did not run: no @babel/core, or a .babelrc was there already"
	fi
	;;
*) fault "the sample at web/package.json did not run: gragas's cache is not below the account's home" ;;
esac

if "$work/gragas" preset --apply; then
	answer=$root/plugins/danger/1.0.0/testdata/cases/8-build/response.json
	for name in run.sh dangerfile.js; do
		jq -j --arg n "$name" '.ok.files[] | select(.path == $n) | .text' "$answer" >"$work/stored"
		diff "$work/stored" "presets/danger/$name" || fault "gragas writes another $name than the stored build answer holds"
	done
else
	fault "gragas preset failed, so the files it writes were not compared"
fi
finish
