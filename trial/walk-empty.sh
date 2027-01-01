#!/usr/bin/env bash
# A trial, never merged: one project set up from an empty folder as a user would, on the rulebook at its
# commit with the shellcheck plugin, built from HEAD_SHA, the checked-out commit, added to it and
# supply.workflows.4 active from warnings up, in this throwaway clone alone. The first check has to end 0, the
# first commit has to go through the hook init prints. In goparts a planted warning in a script with no ending has
# to turn check or the project's run red. web and cli don't follow the part of that rule, so no file is placed for
# shellcheck there, and check has to say so. It approves plugins, so it runs on a hosted runner alone.
#   usage, from the rulebook checkout's root: bash walk-empty.sh <web|cli|goparts> <gragas sha>
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard walk-empty.sh
. .github/ci/gragas-project.sh
. .github/ci/release-checks.sh
locked="$locked shellcheck"

project=$1 sha=$2
head=$(git -C "${GITHUB_WORKSPACE:?}" rev-parse "${HEAD_SHA:?}")
work=${RUNNER_TEMP:?}/walk
mkdir "$work"
p=$work/project

# Each module is built here from the checked-out commit, with the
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
	grep -qaF 'this run takes shellcheck 0.12' "$folder/plugin.wasm" ||
		{ echo "::error::the built module of $name does not hold its run script"; exit 1; }
	jq --arg s "sha256:$sum" '.wasm = $s' "$folder/plugin.json" >"$work/plugin.json"
	cp "$work/plugin.json" "$folder/plugin.json"
done

# The rulebook does not lock this plugin yet: its folder, pin and lock entry are added to this throwaway clone.
for ref in ${PLUGINS:?}; do
	name=${ref%@*} version=${ref#*@}
	plugin=plugins/$name/$version
	[ ! -e "plugins/$name" ] || { echo "::error::the rulebook already holds $name"; exit 1; }
	mkdir -p "$plugin"
	cp -R "$GITHUB_WORKSPACE/$plugin/." "$plugin"
	digest=$(cd "$plugin" && find . -type f | sed 's|^\./||' | bundle_sum .)
	row="  $ref: {tag: $name/v$version, object: untagged, commit: $head, digest: \"$digest\"}"
	ROW=$row awk '/^  tsc@/ { print ENVIRON["ROW"] } { print }' tools.yaml >"$work/tools.yaml"
	cp "$work/tools.yaml" tools.yaml
	grep -Fx "$row" tools.yaml
	jq --arg n "$name" --arg v "$version" --arg d "$digest" \
		'.plugins += [{digest: $d, name: $n, source: "local", version: $v}] | .plugins |= sort_by(.name)' \
		plugins/lock.json >"$work/lock.json"
	cp "$work/lock.json" plugins/lock.json
	git add tools.yaml plugins/lock.json "$plugin"
	sha256sum "$plugin/plugin.wasm"
done

# The rule is in force here: every finding from warnings up, active, an error.
rows=rulebook/base/supply/rules/workflows.jsonl
jq -c 'if .id == "supply.workflows.4" then .status = "active" | .bindings[0] |= ({tool, target, entry: "severity", value: "warning"} + del(.tool, .target, .entry)) else . end' \
	"$rows" >"$work/rows.jsonl"
cp "$work/rows.jsonl" "$rows"
grep -F '"id":"supply.workflows.4"' "$rows" | grep -F '"status":"active"' | grep -F '"entry":"severity"'
[ "$(git diff --numstat -- "$rows" | cut -f1,2)" = $'1\t1' ] || { echo "::error::more than the one row changed"; exit 1; }
git add "$rows"
# The plugin writes this tool's preset, so in this clone the tool's presets are not written by hand.
tools=rulebook/tools.jsonl
sed -E '/"tool_id":"shellcheck"/s/"hand_written_presets":true/"hand_written_presets":false/' "$tools" >"$work/tools.jsonl"
cp "$work/tools.jsonl" "$tools"
[ "$(git diff --numstat -- "$tools" | cut -f1,2)" = $'1\t1' ] || { echo "::error::not one line of the tools changed"; exit 1; }
grep -F '"tool_id":"shellcheck"' "$tools" | grep -F '"hand_written_presets":false'
git add "$tools"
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
git -c user.name=try -c user.email=try@example.invalid commit -q -m "the plugin under trial and its rule"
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
# The machine's tools file names each tool's program, and the rulebook's has no row for ShellCheck: the program
# the workflow downloaded gets one. gg keeps a tools file that is there.
tools_file=$work/home-project/.config/gragas/tools.json
shellcheck_program=$RUNNER_TEMP/shellcheck-v0.12.0/shellcheck
machine "$work/home-project"
jq --arg p "$shellcheck_program" '.tools["shellcheck@0.12.0"] = $p' "$tools_file" >"$work/machine-tools.json"
cp "$work/machine-tools.json" "$tools_file"

# run_check <stage>: check's screen and its rows that were not checked; its exit code is printed and kept.
run_check() {
	code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	gg "$p" check --json >"$work/$1.json" 2>"$work/$1.err" || true
	jq '.not_checked' "$work/$1.json" || cat "$work/$1.json" "$work/$1.err"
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
	printf '#!/bin/sh\ngo build ./...\n' >"$p/scripts/build.sh"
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

[ -x "$shellcheck_program" ] && jq -e --arg p "$shellcheck_program" '.tools["shellcheck@0.12.0"] == $p' "$tools_file" ||
	{ echo "::error::the tools file has no row for ShellCheck"; exit 1; }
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

# web and cli get no file for shellcheck, so there is no run to be green and no control to be red.
if [ "$project" != goparts ]; then
	[ ! -e "$p/.gragas/presets/shellcheck/run.sh" ] || { echo "::error::$project: a run of shellcheck is placed"; exit 1; }
	cat "$work/first.txt" "$work/first.json" | tr -s '[:space:]' ' ' | grep -F 'no file is placed for shellcheck' >/dev/null ||
		{ echo "::error::$project: the first check does not say that no file is placed for shellcheck"; exit 1; }
	echo "WALK $project: no run of shellcheck is placed, and check says so"
	exit 0
fi

# The project's run of the plugin, where init and the apply placed it: green before the control, or it proves nothing.
lint() {
	code=0
	in_project "$p" "$work/home-project" sh .gragas/presets/shellcheck/run.sh >"$work/$1.lint" 2>&1 || code=$?
	cat "$work/$1.lint"
	echo "WALK $project $1: the run of shellcheck ended $code"
}
lint green-end
[ "$code" = 0 ] || { echo "::error::$project: the project's run of shellcheck ends $code at the green end, not 0"; exit 1; }

# The control: one script with no ending and a planted warning, a variable set and never used.
mkdir -p "$p/bin"
printf '#!/bin/sh\nunused=1\n' >"$p/bin/deploy"
git -C "$p" add -A
lint control
linted=$code
run_check control
checked=$code
by_run=no by_check=no
if [ "$linted" != 0 ] && grep -F 'bin/deploy' "$work/control.lint" && grep -F 'SC2034' "$work/control.lint"; then by_run=yes; fi
if [ "$checked" != 0 ] && jq -e 'any(.findings[]?; .fails == true and .rule == "supply.workflows.4")' "$work/control.json"; then by_check=yes; fi
echo "WALK $project: control red by the project's run: $by_run, naming SC2034; by gragas check: $by_check, naming supply.workflows.4"
[ "$by_run$by_check" != nono ] || { echo "::error::$project: the planted warning turns neither red by name, so the green end does not count"; exit 1; }
