#!/usr/bin/env bash
# A trial, never merged: one project set up from an empty folder as a user would, on the rulebook at its
# commit with the modules of PLUGINS, built from HEAD_SHA, the checked-out commit, in place of the ones it holds. The first check has to end 0 and
# the first commit has to go through the hook init prints. It approves plugins, so it runs on a hosted
# runner alone.
#   usage, from the rulebook checkout's root: bash walk-empty.sh <web|cli|goparts> <gragas sha>
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard walk-empty.sh
. .github/ci/gragas-project.sh
. .github/ci/release-checks.sh

project=$1 sha=$2
head=$(git -C "${GITHUB_WORKSPACE:?}" rev-parse "${HEAD_SHA:?}")
work=${RUNNER_TEMP:?}/walk
mkdir "$work"
p=$work/project

# The committed module is older than its source: each module is built here from the checked-out commit, with the
# pinned Go, and stands with its sum in the runner's checkout alone.
[ "$(git -C "$GITHUB_WORKSPACE" rev-parse HEAD)" = "$head" ] && [ -z "$(git -C "$GITHUB_WORKSPACE" status --porcelain)" ] ||
	{ echo "::error::the checkout is not the clean commit $head"; exit 1; }
go_pin=$(sed -n 's/^GOTOOLCHAIN=//p' "$GITHUB_WORKSPACE/gate/pins.conf")
for ref in ${PLUGINS:?}; do
	name=${ref%@*} version=${ref#*@}
	folder=$GITHUB_WORKSPACE/plugins/$name/$version
	GO_PIN=${go_pin:?} sh "$GITHUB_WORKSPACE/gate/build-wasm.sh" "$GITHUB_WORKSPACE/plugins/$name" "$work/$name.wasm"
	cp "$work/$name.wasm" "$folder/plugin.wasm"
	sum=$(sha256sum "$folder/plugin.wasm" | cut -d' ' -f1)
	echo "WALK built $ref from $head: sha256 $sum"
	grep -qaF 'Checksum of every other line' "$folder/plugin.wasm" ||
		{ echo "::error::the built module of $name does not hold the checksum line"; exit 1; }
	jq --arg s "sha256:$sum" '.wasm = $s' "$folder/plugin.json" >"$work/plugin.json"
	cp "$work/plugin.json" "$folder/plugin.json"
done

# Each module under trial goes into this throwaway clone of the rulebook in place of the version it holds,
# with its pin, its lock entry and the digest of its folder.
for ref in ${PLUGINS:?}; do
	name=${ref%@*} version=${ref#*@}
	plugin=plugins/$name/$version
	git rm -rq "plugins/$name"
	mkdir -p "$plugin"
	cp -R "$GITHUB_WORKSPACE/$plugin/." "$plugin"
	digest=$(cd "$plugin" && find . -type f | sed 's|^\./||' | bundle_sum .)
	row="  $ref: {tag: $name/v$version, object: untagged, commit: $head, digest: \"$digest\"}"
	sed -E "s#^  $name@[^:]+: \{.*\}\$#$row#" tools.yaml >"$work/tools.yaml"
	cp "$work/tools.yaml" tools.yaml
	grep -Fx "$row" tools.yaml
	jq --arg n "$name" --arg v "$version" --arg d "$digest" \
		'(.plugins[] | select(.name == $n)) |= (.version = $v | .digest = $d)' plugins/lock.json >"$work/lock.json"
	cp "$work/lock.json" plugins/lock.json
	# The release's self-test holds a fixed sum of each version's two files: the module under trial has its own,
	# written into this clone alone, and both lines are printed for the rulebook's taking of it.
	two=$(printf 'plugin.json\nplugin.wasm\n' | bundle_sum "$plugin")
	echo "WALK release-checks-test.sh held: $(grep -oE "$name@$version sha256:[0-9a-f]+" .github/ci/release-checks-test.sh)"
	echo "WALK release-checks-test.sh holds for this module: $ref $two"
	sed -E "s#$name@$version sha256:[0-9a-f]+#$ref $two#" .github/ci/release-checks-test.sh >"$work/release-checks-test.sh"
	cp "$work/release-checks-test.sh" .github/ci/release-checks-test.sh
	grep -F "$ref $two" .github/ci/release-checks-test.sh
	git add tools.yaml plugins/lock.json .github/ci/release-checks-test.sh "$plugin"
	sha256sum "$plugin/plugin.wasm"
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
[ "$(grep -cFx -e "$after" .github/ci/release.sh)" = 1 ] ||
	{ echo "::error::release.sh does not hold the one line that builds the checkers"; exit 1; }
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
grep -F '/checkers/$name/dist/' .github/ci/release.sh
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

# run_check <stage>: check's screen and its rows that were not checked; its exit code is printed and kept.
run_check() {
	code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	gg "$p" check --json >"$work/$1.json" 2>"$work/$1.err" || true
	jq '.not_checked' "$work/$1.json" || cat "$work/$1.json" "$work/$1.err"
	# for the print alone: the second gragas names both options of a rule that differs; the verdicts are the first's
	[ ! -x "$work/probe/gragas" ] ||
		gragas="$work/probe/gragas" gg "$p" check --json 2>&1 | grep -oE "the options differ from the release's: .{0,600}" || true
	echo "WALK $project $1: gragas check ended $code"
}

# commit_by_hook <message>: a commit as the user makes it, with git's own hook, in the machine gg set up.
commit_by_hook() {
	git -C "$p" add -A
	in_project "$p" "$work/home-project" env GRAGAS_BASE_REF=base \
		GIT_AUTHOR_NAME=try GIT_AUTHOR_EMAIL=try@example.invalid \
		GIT_COMMITTER_NAME=try GIT_COMMITTER_EMAIL=try@example.invalid \
		git commit -q -m "$1"
}

case $project in
web)
	# a second gragas, from a copy of the same source, whose one message also prints both options
	mkdir "$work/probe"
	cp -R "$source" "$work/probe/source"
	held=$work/probe/source/internal/core/link/held.go
	said="\"the options differ from the release's\""
	both="fmt.Sprintf(\"the options differ from the release's: release %v, config %v\", stable(plain(w.Options)), stable(plain(g.Options)))"
	[ "$(grep -cF -e "$said" "$held")" = 1 ] || { echo "::error::held.go does not say it once"; exit 1; }
	sed "s/$said/$both/" "$held" >"$work/probe/held.go"
	cp "$work/probe/held.go" "$held"
	source="$work/probe/source" stamped "$work/probe/gragas" ""
	set_up "$p" react all
	committed "$p" set-up
	git -C "$p" branch -f base
	run_check before-the-places-are-named
	name_places "$p"
	mkdir -p "$p/src/views" "$p/src/routes"
	echo 'export const Home = () => <main>home</main>;' >"$p/src/views/Home.tsx"
	echo "export const home = '/';" >"$p/src/routes/home.ts"
	added=src/views/About.tsx
	text='export const About = () => <main>about</main>;'
	;;
cli)
	set_up "$p" go all
	added=more.go
	text='package main'
	;;
goparts)
	set_up "$p" gates all
	# a project of the part gates names its check folders, or check ends not ready over that alone
	echo '{"check_folders":["scripts"],"checks":[],"format":1}' >"$p/.gragas/checks.json"
	mkdir -p "$p/scripts"
	echo 'go build ./...' >"$p/scripts/build.sh"
	# a script nothing calls is a finding of its own: the CI workflow set_up wrote calls it
	echo '      - run: bash scripts/build.sh' >>"$p/.github/workflows/ci.yml"
	added=more.go
	text='package main'
	;;
*)
	echo "no such project: $project"
	exit 1
	;;
esac
echo "--- init's screen"
cat "$work/init.screen"
committed "$p" walked
git -C "$p" branch -f base

run_check first
[ "$code" = 0 ] || { echo "::error::$project: the first check ends $code, not 0"; exit 1; }

# The pre-commit hook in the words init prints: its two lines have to be on init's screen.
screen=$(tr -s '[:space:]' ' ' <"$work/init.screen")
for line in 'gragas query rules-for-files --files-from - --hook' 'gragas check'; do
	grep -qF -e "$line" <<<"$screen" || { echo "::error::$project: init's screen does not say: $line"; exit 1; }
done
printf '%s\n' '#!/bin/sh' 'set -e' 'echo "WALK the pre-commit hook runs"' \
	'git -c core.quotePath=false diff --cached --name-only --relative --diff-filter=ACMR | gragas query rules-for-files --files-from - --hook' \
	'gragas check' >"$p/.git/hooks/pre-commit"
chmod 755 "$p/.git/hooks/pre-commit"
printf '%s\n' "$text" >"$p/$added"
commit_by_hook "the first commit" || { echo "::error::$project: the first commit does not go through"; exit 1; }
echo "WALK $project: the first commit went through"

[ "$project" = web ] || exit 0

# ESLint is installed and judged, not left out: no row says it was not checked, and one of its rules turned
# off makes check and the commit red.
rows=$(jq '[.not_checked[] | select(.tool == "eslint")] | length' "$work/first.json")
[ "$rows" = 0 ] || { echo "::error::web: $rows rows say ESLint was not checked"; exit 1; }
awk '$0 == "];" { print "  { rules: { \"jsx-a11y-x/no-noninteractive-element-interactions\": \"off\" } }," } { print }' \
	"$p/eslint.config.js" >"$work/eslint.config.js"
cp "$work/eslint.config.js" "$p/eslint.config.js"
grep -F '"jsx-a11y-x/no-noninteractive-element-interactions": "off"' "$p/eslint.config.js"
run_check with-a-rule-off
[ "$code" = 1 ] || { echo "::error::web: with react.lint.3 off check ends $code, not 1"; exit 1; }
jq -e 'any(.findings[]; .fails == true and .rule == "react.lint.3")' "$work/with-a-rule-off.json"
if commit_by_hook "a rule off"; then
	echo "::error::web: the hook let a rule switched off through"
	exit 1
fi
echo "WALK web: ESLint judged the project, and its rule switched off stops the commit"
