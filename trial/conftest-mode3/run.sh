#!/usr/bin/env bash
# Runs each case by the built run.sh, as a project would, and by the proof's argv, and holds both to what is wanted.
set -u
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"
work="$(mktemp -d "${RUNNER_TEMP:-/tmp}/trial.XXXXXX")"
mkdir "$work/checker" "$work/cases"
for f in check.mjs input.mjs places.mjs; do
	curl -fsS -o "$work/checker/$f" "https://raw.githubusercontent.com/birdtable/rulebook/dd0f66001/checkers/sql-files/$f" || exit 1
done
node "$here/cases.mjs" "$work/cases" "$work/checker" || exit 1
(cd "$root/plugins/conftest" && TRIAL_OUT="$work/cases" TRIAL_POLICIES="$here" GOWORK=off go test -count=1 -run '^TestTrialBuild$' .) || exit 1
bad=0
# sums: the names and sums of the project's own files, git's and pnpm's folders apart.
sums() {
	find . \( -name .git -o -name node_modules \) -prune -o -print | LC_ALL=C sort | while IFS= read -r p; do
		if [ -f "$p" ]; then printf '%s %s\n' "$(cksum <"$p")" "$p"; else printf 'entry %s\n' "$p"; fi
	done
}
for dir in "$work"/cases/*; do
	name="${dir##*/}"
	read -r want findings <"$dir/.want"
	cd "$dir" || exit 1
	git init -q . && git -c core.autocrlf=false add -A -f -- . || exit 1
	start=$(date +%s)
	before=$(sums)
	sh .gragas/presets/conftest/run.sh >"$work/$name.out" 2>&1
	got=$?
	[ "$before" = "$(sums)" ] || { echo "TRIAL WRONG $name: the run changed the project's files"; diff <(echo "$before") <(sums); bad=1; }
	seconds=$(($(date +%s) - start))
	proof=- count=-
	if [ -f .proof ]; then
		argv=()
		while IFS= read -r word; do argv+=("$word"); done <.proof
		conftest "${argv[@]}" >"$work/$name.proof" 2>"$work/$name.err"
		proof=$?
		count=$(node -e 'const r = JSON.parse(require("fs").readFileSync(0, "utf8")); console.log(r.reduce((n, x) => n + (x.failures?.length ?? 0), 0))' <"$work/$name.proof")
	fi
	mark=ok
	[ "$got" = "$want" ] && { [ "$proof" = - ] || { [ "$proof" = "$want" ] && [ "$count" = "$findings" ]; }; } || { mark=WRONG; bad=1; }
	echo "TRIAL $mark $name want=$want/$findings run=$got proof=$proof/$count ${seconds}s"
	case $mark-$name in
	WRONG-*) head -c 1500 "$work/$name.out"; echo; [ "$proof" = - ] || { head -c 1500 "$work/$name.proof"; head -c 600 "$work/$name.err"; echo; } ;;
	esac
done
exit $bad
