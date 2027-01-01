#!/usr/bin/env bash
# The start script and rule file the plugin builds, run in made-up projects with the real Danger. Every case is
# run and judged, and the job is red if one is not as wanted.
set -euo pipefail
. "${GITHUB_WORKSPACE:?}/trial/danger/common.sh"

export GIT_AUTHOR_NAME=trial GIT_AUTHOR_EMAIL=trial@example.invalid
export GIT_COMMITTER_NAME=trial GIT_COMMITTER_EMAIL=trial@example.invalid
cases=$root/plugins/danger/1.0.0/testdata/cases
before='{"dependencies":{"a":"1.0.0","b":"1.0.0"}}'
one_bump='{"dependencies":{"a":"1.1.0","b":"1.0.0"}}'
two_bumps='{"dependencies":{"a":"1.1.0","b":"1.1.0"}}'
bad=0

install_danger "$work/tool"
node --version
node "$work/tool/node_modules/danger/distribution/commands/danger.js" --version

# project <name> <package.json before>: a repository with the built files, whose origin/main is the first commit.
project() {
	p=$work/$1
	mkdir -p "$p/.gragas/presets/danger"
	local name
	for name in run.sh dangerfile.js rules.json; do
		jq -j --arg n "$name" '.ok.files[] | select(.path == $n) | .text' "$cases/6-build/response.json" \
			>"$p/.gragas/presets/danger/$name"
		[ -s "$p/.gragas/presets/danger/$name" ] || fail "the stored build answer holds no $name"
	done
	cp -R "$work/tool/node_modules" "$p/node_modules"
	echo node_modules >"$p/.gitignore"
	printf '%s\n' "$2" >"$p/package.json"
	git -C "$p" init -q -b work
	git -C "$p" add -A
	git -C "$p" commit -q -m base
	git -C "$p" update-ref refs/remotes/origin/main HEAD
}

# change <package.json after>: the change under judgment, committed.
change() {
	printf '%s\n' "$1" >"$p/package.json"
	git -C "$p" commit -q -am change
}

# run <case> <red|green> [words the output holds]...
run() {
	local name=$1 want=$2 code=0 got=green word
	shift 2
	(cd "$p" && sh .gragas/presets/danger/run.sh) >"$work/$name.log" 2>&1 || code=$?
	echo "== $name: exit $code"
	cat "$work/$name.log"
	[ "$code" = 0 ] || got=red
	[ "$got" = "$want" ] || { echo "::error::$name is $got, not $want"; bad=1; }
	for word in "$@"; do
		grep -q -F -- "$word" "$work/$name.log" || { echo "::error::$name does not say: $word"; bad=1; }
	done
}

project bad "$before"
change "$two_bumps"
run bad red supply.bumps.1 package.json
# The same run with its report as data: the rule, the file and the line of each fail.
base=$(git -C "$p" merge-base refs/remotes/origin/main HEAD)
(cd "$p" && DANGER_DISABLE_TRANSPILATION=true node node_modules/danger/distribution/commands/danger.js local \
	--base "$base" --failOnErrors --outputJSON --dangerfile .gragas/presets/danger/dangerfile.js) >"$work/report.json" || true
cat "$work/report.json"
echo
jq -e '[.fails[] | select((.message | startswith("supply.bumps.1: ")) and .file == "package.json" and .line == 1)] | length == 1' \
	"$work/report.json" >/dev/null || { echo "::error::the report does not name the rule, package.json and line 1"; bad=1; }

project good "$before"
change "$one_bump"
run good green

# A project with Babel and TypeScript installed, and a Babel config that ends any run that reads it.
for side in bad good; do
	project "babel-$side" '{"type":"module","dependencies":{"a":"1.0.0","b":"1.0.0"}}'
	npm install --prefix "$work/extra" --ignore-scripts --legacy-peer-deps --no-audit --no-fund \
		--before="$(date -u -d '7 days ago' +%Y-%m-%dT%H:%M:%SZ)" --registry=https://registry.npmjs.org/ \
		@babel/core typescript >/dev/null
	cp -R "$work/extra/node_modules/." "$p/node_modules/"
	echo 'throw new Error("a Babel config of the project was read")' >"$p/babel.config.cjs"
	echo '{"compilerOptions": {"strict": true}}' >"$p/tsconfig.json"
	git -C "$p" add -A
	git -C "$p" commit -q -m configs
	git -C "$p" update-ref refs/remotes/origin/main HEAD
	if [ "$side" = bad ]; then
		change '{"type":"module","dependencies":{"a":"1.1.0","b":"1.1.0"}}'
		run "babel-$side" red supply.bumps.1
	else
		change '{"type":"module","dependencies":{"a":"1.1.0","b":"1.0.0"}}'
		run "babel-$side" green
	fi
done

# A local master at the head: taken as the base, it would leave no change and a green run.
project master "$before"
change "$two_bumps"
git -C "$p" branch master HEAD
run master red supply.bumps.1

# A manifest over 1 MiB, which this Danger reads as empty: never green.
filler=$(head -c 1100000 /dev/zero | tr '\0' x)
project large "$(printf '{"description":"%s",\n"dependencies":{"a":"1.0.0","b":"1.0.0"}}' "$filler")"
change "$(printf '{"description":"%s",\n"dependencies":{"a":"1.1.0","b":"1.1.0"}}' "$filler")"
run large red 'read as empty'

# The repository the plugin writes for an example, whole and then broken. A broken one has to end as a run that did
# not happen: never exit 0, and no rule's finding.
plan=$cases/2-plan/response.json
place() {
	local i count path
	mkdir -p "$1"
	count=$(jq '.ok.steps[0].place | length' "$plan")
	for ((i = 0; i < count; i++)); do
		path=$(jq -r --argjson i "$i" '.ok.steps[0].place[$i].path' "$plan")
		mkdir -p "$1/$(dirname "$path")"
		if jq -e --argjson i "$i" '.ok.steps[0].place[$i].data | has("base64")' "$plan" >/dev/null; then
			jq -r --argjson i "$i" '.ok.steps[0].place[$i].data.base64' "$plan" | base64 -d >"$1/$path"
		else
			jq -j --argjson i "$i" '.ok.steps[0].place[$i].data.text' "$plan" >"$1/$path"
		fi
	done
	cp -R "$work/tool/node_modules/." "$1/node_modules/"
}
mapfile -t argv < <(jq -r '.ok.steps[0].argv[]' "$plan")
# placed <folder>: the plan's own words to Danger, with no sandbox and without the plugin's reading of the report.
placed() {
	code=0
	(cd "$1" && node node_modules/danger/distribution/commands/danger.js "${argv[@]}") \
		>"$1.out" 2>"$1.err" || code=$?
	echo "== $(basename "$1"): exit $code"
	cat "$1.out" "$1.err"
}
findings() { jq -e '[.fails[] | select(.message | startswith("supply.bumps.1: "))] | length > 0' "$1.out" >/dev/null 2>&1; }

place "$work/whole"
placed "$work/whole"
if [ "$code" != 1 ] || ! findings "$work/whole"; then echo "::error::the whole repository is not red by the rule"; bad=1; fi

base=${argv[2]}
for broken in no-base-object torn-base-object no-head-ref; do
	place "$work/$broken"
	object=$work/$broken/.git/objects/${base:0:2}/${base:2}
	[ -f "$object" ] || fail "the plan places no object of its base"
	case $broken in
	no-base-object) rm "$object" ;;
	torn-base-object) echo torn >"$object" ;;
	no-head-ref) rm "$work/$broken/.git/refs/heads/main" ;;
	esac
	placed "$work/$broken"
	if [ "$code" = 0 ] || findings "$work/$broken"; then echo "::error::$broken does not end as a run that did not happen"; bad=1; fi
done

exit "$bad"
