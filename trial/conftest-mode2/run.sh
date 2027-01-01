#!/usr/bin/env bash
# Runs each case by the built run.sh, as a project would, and by the proof's argv, and holds both to the code wanted.
set -u
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"
work="$(mktemp -d)"
mkdir "$work/checker" "$work/cases"
for f in check.mjs input.mjs classes.json; do
	curl -fsS -o "$work/checker/$f" "https://raw.githubusercontent.com/birdtable/rulebook/b7cf0fdfb6b6c8c08729611cb950ce8694d4a742/checkers/licence-exceptions/$f" || exit 1
done
node "$here/cases.mjs" "$work/cases" "$work/checker" || exit 1
(cd "$root/plugins/conftest" && TRIAL_OUT="$work/cases" TRIAL_POLICIES="$here" GOWORK=off go test -count=1 -run '^TestTrialBuild$' .) || exit 1
bad=0
for dir in "$work"/cases/*; do
	name="${dir##*/}"
	want="$(cat "$dir/.want")"
	cd "$dir" || exit 1
	git init -q . && git add -A -f -- . || exit 1
	start=$(date +%s)
	sh .gragas/presets/conftest/run.sh >"$work/$name.out" 2>&1
	got=$?
	seconds=$(($(date +%s) - start))
	proof=-
	if [ -f .proof ]; then
		argv=()
		while IFS= read -r word; do argv+=("$word"); done <.proof
		conftest "${argv[@]}" >"$work/$name.proof" 2>&1
		proof=$?
	fi
	mark=ok
	# A probe is read, not judged.
	case $name in
	probe-*) mark=seen ;;
	*) [ "$got" = "$want" ] && { [ "$proof" = - ] || [ "$proof" = "$want" ]; } || { mark=WRONG; bad=1; } ;;
	esac
	echo "$mark $name want=$want run=$got proof=$proof ${seconds}s"
	case $mark-$name in
	WRONG-* | seen-* | ok-mode-* | ok-all-three | ok-*-bad-*) head -c 900 "$work/$name.out"; echo ;;
	esac
done
exit $bad
