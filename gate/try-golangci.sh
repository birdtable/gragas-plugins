#!/bin/sh
# start only, not for landing: what does a project see when it takes golangci-lint 5.0.0, on rulebook 2.0.0 and on a
# release that places golangci.yml? Every step prints what was said and its exit code; nothing here passes or fails
# on the answer. It approves a plugin, so it refuses anywhere but on a GitHub-hosted runner.
set -u
if [ "${GITHUB_ACTIONS:-}" != true ] || [ "${RUNNER_ENVIRONMENT:-}" != github-hosted ]; then
	echo "refused: not on a GitHub-hosted runner" >&2
	exit 1
fi

plugins=$PWD/plugins
commit=3c9a1fa43e4023389f3d4521dff12ff25bdc41a9
# The rulebook's main commit v2.0.0 was cut from, its parent.
book_commit=76b20b8b19f032c4fa19ea4326aaaeb96d05bef8
T=$(mktemp -d "$RUNNER_TEMP/try-XXXXXX") || exit 1
chmod 700 "$T"
mkdir "$T/bin" "$T/tools" "$T/releases" "$T/releases/2.0.0" "$T/state" "$T/project" || exit 1

GOBIN=$T/bin GOWORK=off GOFLAGS=-mod=mod GOPRIVATE=github.com/birdtable go install \
	-ldflags "-X main.version=v0.5.0 -X main.commit=$commit" "github.com/birdtable/gragas/cmd/gragas@$commit" || exit 1
GOBIN=$T/tools GOWORK=off GOFLAGS=-mod=mod go install github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0 || exit 1
# gragas leaves a PATH folder another account can write to out of a run, so Go is copied.
cp -R "$(go env GOROOT)" "$T/go" || exit 1
chmod -R go-w "$T/go" "$T/bin" "$T/tools"

git config --global user.name try
git config --global user.email try@example.invalid
git config --global init.defaultBranch main
export XDG_STATE_HOME="$T/state" GRAGAS_CONFIG="$T/settings.yaml" GOTOOLCHAIN=local
export PATH="$T/bin:$T/go/bin:$PATH"

step() {
	echo
	echo "== STEP $*"
	"$@" 2>&1
	echo "== EXIT $?"
}
# approve <ref>: shows what is approved, then approves that digest.
approve() {
	shown=$(gragas plugin approve "$1" 2>&1)
	printf '%s\n' "$shown"
	digest=$(printf '%s\n' "$shown" | grep -oE 'sha256:[0-9a-f]{64}' | tail -n 1)
	step gragas plugin approve "$1" --digest "$digest" --apply
}
# look <label>: what lies in the project for golangci-lint, and what the tool itself would pick by hand.
look() {
	echo
	echo "== LOOK $1"
	ls -la .gragas/presets/golangci-lint/ 2>&1
	ls -a . | grep -i golangci || echo "no golangci file at the project's root"
	step "$T/tools/golangci-lint" config path
}
checks() {
	step gragas preset --check
	step gragas check
}

git clone -q https://github.com/birdtable/rulebook "$T/book" || exit 1
git -C "$T/book" archive v2.0.0 | tar -x -C "$T/releases/2.0.0" || exit 1

p=$T/project
{
	printf 'version: 1\nprograms:\n  git: "%s"\n' "$(command -v git)"
	printf 'tool-paths:\n'
	for dir in project moved edited; do
		printf '  "%s/%s":\n    "golangci-lint@2.15.0": "%s/tools/golangci-lint"\n' "$T" "$dir" "$T"
	done
} >"$GRAGAS_CONFIG"

cd "$p" || exit 1
git init -q
printf 'module example.invalid/try\n\ngo 1.27\n' >go.mod
printf '// Package main does nothing.\npackage main\n\nfunc main() {}\n' >main.go
echo "######## 1: rulebook 2.0.0, plugin 3.1.0"
step gragas init --kind project --rulebook gragas-rules --from "$T/book" --version 2.0.0 --parts arch,code --apply
step gragas plugin list
step gragas plugin add "$plugins/golangci-lint/3.1.0" --apply
approve golangci-lint@3.1.0
git add -A
git commit -qm state
look before
checks
# Two copies of this state, for part 3.
cp -R "$p" "$T/moved"
cp -R "$p" "$T/edited"

echo "######## 2: the same project, plugin 5.0.0, still on rulebook 2.0.0"
step gragas plugin upgrade "$plugins" golangci-lint@5.0.0 --apply
approve golangci-lint@5.0.0
step gragas preset --apply
look "5.0.0 on book 2.0.0"
checks

echo "######## 3: a release that places golangci.yml"
cd "$T/book" || exit 1
git checkout -q "$book_commit"
step gragas plugin upgrade "$plugins" golangci-lint@5.0.0 --apply
# preset writes the book's presets only with every plugin of its lock approved.
step gragas plugin approve --from-lock --apply
step gragas preset --apply
step ls -a presets/golangci-lint
# No rule differs from 2.0.0, so a release compared with it is "nothing to release": this one is cut as a first
# release, which takes the version the book declares. The book declares 1.5.0, and a min_engine older than the
# 0.5.0 that v0.5.0 releases at.
sed -e '1s/"version":"1\.5\.0"/"version":"2.1.0"/' -e '1s/"min_engine":"0\.4\.0"/"min_engine":"0.5.0"/' \
	rulebook/rulebook.jsonl >"$T/rulebook.jsonl" || exit 1
mv "$T/rulebook.jsonl" rulebook/rulebook.jsonl || exit 1
git add -A
git commit -qm "the book with golangci-lint 5.0.0"
step gragas validate
step gragas release --releases "$T/releases" --apply
new=$(ls "$T/releases" | grep -v '^2\.0\.0$' | tail -n 1)
echo "== NEW RELEASE: ${new:-none}"
if [ -z "$new" ]; then
	exit 0
fi
step gragas release tag "$T/releases/$new" --apply

for dir in moved edited; do
	cd "$T/$dir" || exit 1
	echo "######## 3, $dir: the project that holds golangci.json takes release $new"
	if [ "$dir" = edited ]; then
		# The edit counts only on a tracked file: the append would make one where there is none.
		step git ls-files .gragas/presets/golangci-lint
		echo >>.gragas/presets/golangci-lint/golangci.json
		git commit -qam "a hand edit of the placed file"
	fi
	step gragas plugin upgrade "$plugins" golangci-lint@5.0.0 --apply
	approve golangci-lint@5.0.0
	step gragas upgrade
	step gragas upgrade --apply
	look "$dir after the upgrade"
	checks
done
