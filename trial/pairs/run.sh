#!/usr/bin/env bash
# run.sh <pairs|cost-many>: runs each case by the built run.sh, as a project would, and by the proof's argv, and
# holds both to the code wanted.
set -u
here="$(cd "$(dirname "$0")" && pwd)"
root="$(cd "$here/../.." && pwd)"
set="$1"
work="$(mktemp -d "${RUNNER_TEMP:-/tmp}/pairs.XXXXXX")"
out="$work/cases"
command -v cygpath >/dev/null && work="$(cygpath -u "$work")" && out="$(cygpath -m "$work/cases")"
mkdir "$work/checker" "$work/cases"
for f in check.mjs input.mjs classes.json; do
	curl -fsS -o "$work/checker/$f" "https://raw.githubusercontent.com/birdtable/rulebook/b7cf0fdfb6b6c8c08729611cb950ce8694d4a742/checkers/licence-exceptions/$f" || exit 1
done
node "$here/cases.mjs" "$out" "$(command -v cygpath >/dev/null && cygpath -m "$work/checker" || echo "$work/checker")" "$set" || exit 1
(cd "$root/plugins/conftest" && TRIAL_OUT="$out" TRIAL_POLICIES="$(command -v cygpath >/dev/null && cygpath -m "$here" || echo "$here")" GOWORK=off go test -count=1 -run '^TestTrialBuild$' .) || exit 1
bad=0
if [ "$set" = pairs ]; then
	licences=("$work"/cases/licences-*)
	[ "${#licences[@]}" = 33 ] || { echo "WRONG: ${#licences[@]} licence cases, wanted 33"; bad=1; }
fi
for dir in "$work"/cases/*; do
	name="${dir##*/}"
	want="$(cat "$dir/.want")"
	cd "$dir" || exit 1
	git init -q . && git -c core.autocrlf=false add -A -f -- . || exit 1
	before=$(git status --porcelain --untracked-files=all | cksum)
	start=$(date +%s)
	sh .gragas/presets/conftest/run.sh >"$work/$name.out" 2>"$work/$name.err"
	got=$?
	[ "$before" = "$(git status --porcelain --untracked-files=all | cksum)" ] || { echo "WRONG $name: the run changed the project's files"; bad=1; }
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
	if [ "$name" = cost-many ] && [ "${OS:-}" = Windows_NT ]; then
		# Windows' command line holds less: an end that isn't 0, the reason on stderr, and nothing that reads as green.
		want='not 0, Argument list too long'
		[ "$got" != 0 ] && grep -q 'Argument list too long' "$work/$name.err" && ! grep -q -E '[0-9]+ tests?,' "$work/$name.out" || { mark=WRONG; bad=1; }
	else
		[ "$got" = "$want" ] && { [ "$proof" = - ] || [ "$proof" = "$want" ]; } || { mark=WRONG; bad=1; }
	fi
	echo "$mark $name want=$want run=$got proof=$proof ${seconds}s"
	case $mark-$name in
	WRONG-* | ok-mode-* | ok-cost-many | ok-*-bad-*) head -c 900 "$work/$name.out"; head -c 600 "$work/$name.err"; echo ;;
	esac
done
exit $bad
