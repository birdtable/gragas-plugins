#!/usr/bin/env bash
# A trial, never merged: one project set up from an empty folder as a user would, on the rulebook at its
# commit with the modules of PLUGINS at HEAD_SHA in place of the ones it holds. The first check has to end 0 and
# the first commit has to go through the hook init prints. It approves plugins, so it runs on a hosted
# runner alone.
#   usage, from the rulebook checkout's root: bash walk-empty.sh <web|cli|goparts> <gragas sha>
set -euo pipefail
. .github/ci/gragas-tries-lib.sh
guard walk-empty.sh
. .github/ci/gragas-project.sh
. .github/ci/release-checks.sh
. .github/ci/samples-lib.sh
. .github/ci/pins.sh

project=$1 sha=$2
head=$(git -C "${GITHUB_WORKSPACE:?}" rev-parse "${HEAD_SHA:?}")
work=${RUNNER_TEMP:?}/walk
mkdir "$work"
p=$work/project

# Each module under trial goes into this throwaway clone of the rulebook in place of the version it holds,
# with its pin, its lock entry and the digest of its folder.
# A release ships plugin.json and plugin.wasm alone, and a project's lock holds the digest of those two.
for ref in ${PLUGINS:?}; do
	name=${ref%@*} version=${ref#*@}
	plugin=plugins/$name/$version
	# A rulebook that does not lock the plugin never loads it, and a walk of it would be green and show nothing.
	jq -e --arg n "$name" 'any(.plugins[]; .name == $n)' plugins/lock.json >/dev/null ||
		{ echo "::error::the rulebook at $RULEBOOK_SHA does not lock $name"; exit 1; }
	git rm -rq "plugins/$name"
	mkdir -p "$plugin"
	git -C "$GITHUB_WORKSPACE" archive "$head:$plugin" | tar -x -C "$plugin"
	digest=$(cd "$plugin" && find . -type f | sed 's|^\./||' | bundle_sum .)
	row="  $ref: {tag: $name/v$version, object: untagged, commit: $head, digest: \"$digest\"}"
	sed -E "s#^  $name@[^:]+: \{.*\}\$#$row#" tools.yaml >"$work/tools.yaml"
	cp "$work/tools.yaml" tools.yaml
	grep -Fx "$row" tools.yaml
	jq --arg n "$name" --arg v "$version" --arg d "$digest" \
		'(.plugins[] | select(.name == $n)) |= (.version = $v | .digest = $d)' plugins/lock.json >"$work/lock.json"
	cp "$work/lock.json" plugins/lock.json
	two=$(printf 'plugin.json\nplugin.wasm\n' | bundle_sum "$plugin")
	echo "$name $two" >>"$work/digests"
	# The release's checks hold a fixed answer of some versions' two files: a row of this one takes the module's.
	answers=.github/ci/release-checks-test.sh
	held="^((two_files=\")?${ref//./\\.}) sha256:[0-9a-f]{64}"
	if grep -qE "$held" "$answers"; then
		sed -E "s#$held#\\1 $two#" "$answers" >"$work/answers"
		if cmp -s "$work/answers" "$answers"; then
			echo "::error::the fixed answer of $ref did not change"
			exit 1
		fi
		cp "$work/answers" "$answers"
		git add "$answers"
	fi
	git add tools.yaml plugins/lock.json "$plugin"
	sha256sum "$plugin/plugin.wasm"
done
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

# Every program the release's rules ask for, as samples.sh sets a sample up, and cspell and lychee besides. Each is
# named in the machine's tools file, which the first gg writes once.
locked="$locked dependency-cruiser spectral html-validate stylelint cspell"
more_programs
read -r lychee sum <<<"$(sed -n -E 's#^lychee: \{version: ([0-9]+\.[0-9]+\.[0-9]+), linux_amd64: "sha256:([0-9a-f]{64})"\}$#\1 \2#p' tools.yaml)"
curl --fail --silent --show-error --location --retry 3 --output "$work/bin/lychee.tar.gz" \
	"https://github.com/lycheeverse/lychee/releases/download/lychee-v$lychee/lychee-x86_64-unknown-linux-gnu.tar.gz"
echo "$sum  $work/bin/lychee.tar.gz" | sha256sum --check --quiet
mkdir "$work/lychee"
tar -xzf "$work/bin/lychee.tar.gz" -C "$work/lychee"
cp "$(find "$work/lychee" -type f -name lychee)" "$work/bin/lychee"
cspell=$(jq -er '.wiring.install[] | select(startswith("cspell@"))' plugins/cspell/*/plugin.json)
more_tools=$(jq --arg c "$cspell" --arg cb "$work/bin/npm/bin/cspell" --arg l "lychee@$lychee" --arg lb "$work/bin/lychee" \
	'. + {($c): $cb, ($l): $lb}' <<<"$more_tools")

# run_check <stage>: check's screen and its rows that were not checked; its exit code is printed and kept.
run_check() {
	code=0
	gg "$p" check >"$work/$1.txt" 2>&1 || code=$?
	cat "$work/$1.txt"
	gg "$p" check --json >"$work/$1.json" 2>"$work/$1.err" || true
	jq '.not_checked' "$work/$1.json" || cat "$work/$1.json" "$work/$1.err"
	echo "WALK $project $1: gragas check ended $code"
	# a red check has to say which module made it red, since either can go out alone
	[ "$code" = 0 ] || jq -c '.findings[]? | select(.fails == true)' "$work/$1.json" || true
}

# named <stage> <text>: the check's screen or its data holds the text.
named() {
	grep -qF -e "$2" "$work/$1.txt" "$work/$1.json" ||
		{ echo "::error::$project $1: the output of check does not name $2"; exit 1; }
}

# loaded <plugin>: the project holds the digest of the files a release ships of the module under trial, so that module is the one it runs.
loaded() {
	digest=$(awk -v n="$1" '$1 == n { print $2 }' "$work/digests")
	grep -rqF -e "${digest:?}" "$p/.gragas" ||
		{ echo "::error::$project: .gragas does not hold the digest of $1 under trial"; exit 1; }
}

# commit_by_hook <message>: a commit as the user makes it, with git's own hook, in the machine gg set up.
commit_by_hook() {
	git -C "$p" add -A
	in_project "$p" "$work/home-project" env GRAGAS_BASE_REF=base \
		GIT_AUTHOR_NAME=try GIT_AUTHOR_EMAIL=try@example.invalid \
		GIT_COMMITTER_NAME=try GIT_COMMITTER_EMAIL=try@example.invalid \
		git commit -q -m "$1"
}

# set_up has run wire already, and wire counts its jobs from 1 each time: the first call's jobs get another name.
wire_again() {
	sed 's/^  wired-/  set-up-/' "$p/.github/workflows/ci.yml" >"$work/ci.yml"
	cp "$work/ci.yml" "$p/.github/workflows/ci.yml"
	wire "$p"
}

case $project in
web)
	set_up "$p" react all
	committed "$p" set-up
	git -C "$p" branch -f base
	run_check before-the-places-are-named
	# cspell's rules are in the part docs, which a react project does not follow until its pin says so.
	jq '(.. | objects | select(has("tags")) | .tags) += ["part:docs"]' "$p/.gragas/pin.json" >"$work/pin.json"
	grep -qF part:docs "$work/pin.json" || { echo "::error::web: .gragas/pin.json has no tags to add to"; exit 1; }
	cp "$work/pin.json" "$p/.gragas/pin.json"
	name_places "$p" "$(sample_places react | jq -c 'del(.layers)')" | tee "$work/preset.screen"
	# cspell's settings take the placed file, by the value preset prints.
	placed=$(sed -n -E 's/^cspell needs a line, which gragas never writes: "([^"]+)" goes in .*/\1/p' "$work/preset.screen" | tail -n 1)
	[ -n "$placed" ] || { echo "::error::web: preset prints no import line for cspell"; exit 1; }
	jq -n --arg i "$placed" '{version: "0.2", import: [$i]}' >"$p/cspell.json"
	mkdir -p "$p/src/views" "$p/src/routes"
	echo 'export const Home = () => <main>home</main>;' >"$p/src/views/Home.tsx"
	echo "export const home = '/';" >"$p/src/routes/home.ts"
	added=src/views/About.tsx
	text='export const About = () => <main>about</main>;'
	wire_again
	;;
cli)
	set_up "$p" go all
	release_package "$p"
	wire_again
	added=more.go
	text='package main'
	;;
goparts)
	set_up "$p" gates all
	release_package "$p"
	# the lock file that brings asks for the manifests' place, and two supply rules for these files, as in go-cli
	name_places "$p" '{"manifests":["package.json"]}'
	cp .github/ci/samples/go-cli/.changie.yaml "$p/.changie.yaml"
	mkdir -p "$p/.config"
	cp .github/ci/samples/go-cli/.config/goreleaser.yml "$p/.config/goreleaser.yml"
	# a project of the part gates names its check folders, or check ends not ready over that alone
	echo '{"check_folders":["scripts"],"checks":[],"format":1}' >"$p/.gragas/checks.json"
	mkdir -p "$p/scripts"
	echo 'go build ./...' >"$p/scripts/build.sh"
	# a script nothing calls is a finding of its own: a CI job calls it, its own, since set_up's last job ends in a
	# line that check wants nothing after
	printf '  build:\n    runs-on: ubuntu-latest\n    steps:\n      - run: bash scripts/build.sh\n' >>"$p/.github/workflows/ci.yml"
	wire_again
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

jq . "$work/first.json"
case $project in
goparts)
	loaded golangci-lint
	# One rule the project holds, switched off in its own config: check ends 1 over it, and the hook stops the commit.
	mkdir -p "$p/.gragas/presets/golangci-lint"
	printf 'linters:\n  disable:\n    - errcheck\n' >"$p/.gragas/presets/golangci-lint/project.yml"
	git -C "$p" add -A
	run_check with-a-rule-off
	[ "$code" = 1 ] || { echo "::error::goparts: with errcheck off check ends $code, not 1"; exit 1; }
	jq -e 'any(.findings[]; .fails == true and .rule == "go.errors.1")' "$work/with-a-rule-off.json" ||
		{ echo "::error::goparts: no failing finding of go.errors.1"; exit 1; }
	if commit_by_hook "a rule off"; then
		echo "::error::goparts: the hook let a rule switched off through"
		exit 1
	fi
	echo "WALK goparts: golangci-lint under trial judged the project, and its rule switched off stops the commit"
	exit 0
	;;
cli) exit 0 ;;
esac
loaded cspell
if grep -qF -e 'the file placed for cspell holds none' -e 'no file is placed for cspell' "$work/first.txt" "$work/first.json"; then
	echo "::error::web: cspell's file holds none of the release's rules"
	exit 1
fi
jq -e '[.not_checked[] | select(.tool == "cspell" and (.msg | test("not found|not judged|not checked|no installed build|holds none|no file is placed")))] | length == 0' "$work/first.json" ||
	{ echo "::error::web: a row says cspell was not judged"; exit 1; }
echo "WALK web: cspell under trial holds its rules in the first check"

# The project's own cspell settings: the file written above, and no other of that name at its root.
settings=$(find "$p" -maxdepth 1 -name '*cspell*' -type f)
echo "WALK web: cspell settings at the root: ${settings:-none}"
[ "$settings" = "$p/cspell.json" ] || { echo "::error::web: not the one cspell settings file written above"; exit 1; }
cp "$settings" "$work/settings.own"

# own_setting <stage> <jq filter>: one change to the project's settings, then check.
own_setting() {
	jq "$2" "$work/settings.own" >"$work/settings.changed" ||
		{ echo "::error::web: $settings is not plain JSON"; exit 1; }
	cp "$work/settings.changed" "$settings"
	cat "$settings"
	git -C "$p" add -A
	run_check "$1"
}

# A word with ! in the project's own flagWords: what check ends on and what it says is read by a person.
own_setting flag-word '.flagWords = ((.flagWords // []) + ["!hte"])'
named flag-word cspell
jq . "$work/flag-word.json"

# en where the rule asks for en-GB: check's own settings hold the line, covered, with the project's value as JSON text.
own_setting plain-en '.language = "en"'
jq . "$work/plain-en.json"
jq -e --arg rule docs.spelling.1 'any(.own[]?; .tool == "cspell" and .key == $rule and .word == "covered" and .value == "\"en\"")' \
	"$work/plain-en.json" ||{ echo "::error::web: no covered row of cspell gives the project's language, en"; exit 1; }
