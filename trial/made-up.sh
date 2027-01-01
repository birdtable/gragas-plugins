#!/usr/bin/env bash
# A trial, never merged: a web project set up from an empty folder as a user would, on the rulebook at its
# commit, with the committed modules of PLUGINS in place of the ones it holds. Its pin then lowers two limits,
# and the project's own ESLint and gragas check are asked again. It approves plugins, so it runs on a hosted
# runner alone.
#   usage, from the rulebook checkout's root: bash made-up.sh <gragas sha>
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard made-up.sh
. .github/ci/gragas-project.sh
. .github/ci/release-checks.sh

sha=$1
head=$(git -C "${GITHUB_WORKSPACE:?}" rev-parse HEAD)
work=${RUNNER_TEMP:?}/made-up
mkdir "$work"
p=$work/project

fail() {
	echo "::error::$*"
	exit 1
}

# The modules are the committed ones, none built here: plugins/ is that of MODULE_SHA, byte for byte.
git -C "$GITHUB_WORKSPACE" diff --quiet "${MODULE_SHA:?}" "$head" -- plugins || fail "plugins/ differs from $MODULE_SHA"

# Each module goes into this throwaway clone of the rulebook in place of the version it holds, with its pin,
# its lock entry and the digest of its folder.
for ref in ${PLUGINS:?}; do
	name=${ref%@*} version=${ref#*@}
	plugin=plugins/$name/$version
	git rm -rq "plugins/$name"
	mkdir -p "$plugin"
	cp -R "$GITHUB_WORKSPACE/$plugin/." "$plugin"
	echo "TRIAL $ref: sha256 $(sha256sum "$plugin/plugin.wasm" | cut -d' ' -f1)"
	digest=$(cd "$plugin" && find . -type f | sed 's|^\./||' | bundle_sum .)
	row="  $ref: {tag: $name/v$version, object: untagged, commit: $head, digest: \"$digest\"}"
	sed -E "s#^  $name@[^:]+: \{.*\}\$#$row#" tools.yaml >"$work/tools.yaml"
	cp "$work/tools.yaml" tools.yaml
	grep -Fx "$row" tools.yaml
	jq --arg n "$name" --arg v "$version" --arg d "$digest" \
		'(.plugins[] | select(.name == $n)) |= (.version = $v | .digest = $d)' plugins/lock.json >"$work/lock.json"
	cp "$work/lock.json" plugins/lock.json
	two=$(printf 'plugin.json\nplugin.wasm\n' | bundle_sum "$plugin")
	sed -E "s#$name@$version sha256:[0-9a-f]+#$ref $two#" .github/ci/release-checks-test.sh >"$work/release-checks-test.sh"
	cp "$work/release-checks-test.sh" .github/ci/release-checks-test.sh
	git add tools.yaml plugins/lock.json .github/ci/release-checks-test.sh "$plugin"
done
# release.sh approves and releases with the gragas that the rulebook pins, which may not know a manifest member of
# a module under trial: in this clone the pin is the gragas under trial.
row="gragas: {commit: $sha}"
sed -E "s#^gragas: \{commit: [0-9a-f]{40}\}\$#$row#" tools.yaml >"$work/tools.yaml"
cp "$work/tools.yaml" tools.yaml
grep -Fx "$row" tools.yaml
git add tools.yaml
# That gragas also wants a built checker's dist/ in the clone's own checkers/<name>, and release.sh builds it
# beside the clone: in this clone alone, build() copies it there once the checkers are built.
after=$'\tcheckers "$n"'
[ "$(grep -cFx -e "$after" .github/ci/release.sh)" = 1 ] || fail "release.sh does not hold the one line that builds the checkers"
cat >"$work/dist.sh" <<'EOF'
	for dist in "$work/b$n"/checkers/*/dist; do
		name=$(basename "${dist%/dist}")
		cp -R "$dist" "$work/b$n/clone/checkers/$name/dist"
		echo "/checkers/$name/dist/" >>"$work/b$n/clone/.git/info/exclude"
	done
EOF
AFTER=$after awk -v add="$work/dist.sh" '{ print } $0 == ENVIRON["AFTER"] { while ((getline line <add) > 0) print line }' \
	.github/ci/release.sh >"$work/release.sh"
cp "$work/release.sh" .github/ci/release.sh
git add .github/ci/release.sh
git -c user.name=try -c user.email=try@example.invalid commit -q -m "the modules under trial"
# The release is built from a commit shared with origin/main, which in this clone is now that one.
git update-ref refs/remotes/origin/main HEAD

root=$PWD
build_gragas "$sha"
rulebook_source
source=$work/build/source
# a build from a sha has no version stamp, and calls itself older than the release asks for.
engine=v$(jq -er .min_engine "$work/rulebook/rulebook.json")
stamped "$work/stamped/gragas" ""
gragas=$work/stamped/gragas
fetch_tools
export PATH="$work/stamped:$PATH"

# run_check <stage>: gragas check has to end 0.
run_check() {
	local code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	echo "TRIAL $1: gragas check ended $code"
	[ "$code" = 0 ] || fail "$1: gragas check ends $code, not 0"
}

# eslint_says <stage> <wanted exit code> <wanted errors> <file>...: the project's own ESLint on those files. The
# wanted errors are "<file> <rule>" lines, sorted; none for a pass.
eslint_says() {
	local stage=$1 want=$2 errors=$3 code=0 got
	shift 3
	(cd "$p" && node_modules/.bin/eslint --format json "$@") >"$work/$stage.json" || code=$?
	jq -r '.[] | (.filePath | split("/") | last) as $f | .messages[] |
		"TRIAL \($f):\(.line) \(.ruleId) severity \(.severity): \(.message)"' "$work/$stage.json"
	echo "TRIAL $stage: eslint $* ended $code"
	[ "$code" = "$want" ] || fail "$stage: ESLint ends $code, not $want"
	got=$(jq -r '.[] | (.filePath | split("/") | last) as $f | .messages[] | select(.severity == 2) |
		"\($f) \(.ruleId)"' "$work/$stage.json" | sort)
	[ "$got" = "$errors" ] || fail "$stage: the errors are not the wanted ones: $got"
}

# limits <stage> <max-lines> <max-params>: what the config ESLint builds for a source file holds of the two rules.
limits() {
	local stage=$1 held
	(cd "$p" && node_modules/.bin/eslint --print-config src/many.ts) >"$work/$stage.config.json"
	held=$(jq -c '.rules | with_entries(select(.key | test("max-(lines|params)$")))' "$work/$stage.config.json")
	echo "TRIAL $stage: the config of src/many.ts holds $held"
	grep -rnE 'max-(lines|params)"' "$p/.gragas/presets/eslint" | sed "s/^/TRIAL $stage preset: /" || true
	jq -e --argjson l "$2" --argjson m "$3" \
		'.rules["max-lines"][0] == 2 and .rules["max-lines"][1].max == $l
		and .rules["max-params"][0] == 2 and .rules["max-params"][1].max == $m' "$work/$stage.config.json" >/dev/null ||
		fail "$stage: the config does not hold max-lines $2 and max-params $3"
}

# numbered <count> <file>: that many lines of code, each a line of its own.
numbered() {
	local i
	for i in $(seq 1 "$1"); do echo "export const v$i = $i;"; done >"$2"
	[ "$(wc -l <"$2")" -eq "$1" ] || fail "$2 does not hold $1 lines"
}

# The two limits are rules of the base part code: the project follows it beside ts and react.
follow_words() { echo "--tags part:ts,part:react,part:code,kind:web-app"; }
set_up "$p" react all
committed "$p" set-up
git -C "$p" branch -f base
name_places "$p"
mkdir -p "$p/src/views" "$p/src/routes"
echo 'export const Home = () => <main>home</main>;' >"$p/src/views/Home.tsx"
echo "export const home = '/';" >"$p/src/routes/home.ts"
committed "$p" walked
git -C "$p" branch -f base
run_check before-the-change

# The four files are not committed: gragas check judges the files git tracks.
numbered 301 "$p/src/long.ts"
numbered 300 "$p/src/fits.ts"
echo 'export const four = (a: number, b: number, c: number, d: number): number => a + b + c + d;' >"$p/src/many.ts"
echo 'export const three = (a: number, b: number, c: number): number => a + b + c;' >"$p/src/few.ts"

limits before 1000 4
eslint_says before-all 0 "" src/long.ts src/fits.ts src/many.ts src/few.ts

jq '.change = ((.change // []) + [
	{rule: "code.size.1", tool: "eslint", key: "max-lines", value: {max: 300}, reason: "a trial of a lower limit"},
	{rule: "code.size.4", tool: "eslint", key: "max-params", value: {max: 3}, reason: "a trial of a lower limit"}
])' "$p/.gragas/pin.json" >"$work/pin.json"
cp "$work/pin.json" "$p/.gragas/pin.json"
gg "$p" preset --apply
echo "TRIAL the pin's change: $(jq -c .change "$p/.gragas/pin.json")"

limits after 300 3
eslint_says after-over 1 $'long.ts max-lines\nmany.ts max-params' src/long.ts src/many.ts
eslint_says after-within 0 "" src/fits.ts src/few.ts

# gragas check with the change in the pin, on the project as it is committed: the four files stay out of it.
mkdir "$work/aside"
mv "$p/src/long.ts" "$p/src/fits.ts" "$p/src/many.ts" "$p/src/few.ts" "$work/aside/"
committed "$p" the-limits-lowered
run_check with-the-change
echo "TRIAL the made-up project is green"
