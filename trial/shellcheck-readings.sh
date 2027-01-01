# A trial, never merged: the built script with the real ShellCheck 0.12.0, over what was read with 0.11.0.
set -u
root=$PWD
built=$(mktemp -d)
work=$(mktemp -d)
(cd plugins/shellcheck && TRIAL_OUT="$built" GOWORK=off go test -count=1 -v -run '^TestTrialWritesTheScript$' .) || exit 1
shellcheck --version
bad=0

# ask <case> <green|red> <words the output holds> <file> <text>
ask() {
	mkdir -p "$work/$1/.gragas/presets/shellcheck" "$work/$1/$(dirname "$4")"
	cd "$work/$1" || exit 1
	cp "$built/run.sh" .gragas/presets/shellcheck/run.sh
	printf '%b' "$5" >"$4"
	git init -q && git add -A
	code=0
	said=$(sh .gragas/presets/shellcheck/run.sh 2>&1) || code=$?
	got=green
	[ "$code" = 0 ] || got=red
	if [ "$got" = "$2" ] && grep -q -F -- "$3" <<<"$said"; then
		echo "TRIAL $1 ok: $got"
	else
		echo "TRIAL $1 NOT: $got ($code), wanted $2 $3"
		bad=1
	fi
	echo "$said"
	cd "$root" || exit 1
}

# alone <case> <file> <flags>...: ShellCheck by itself passes the file, so the script's own word is what holds it.
alone() {
	name=$1 file=$2
	shift 2
	if (cd "$work/$name" && shellcheck --norc --severity=info "$@" "$file"); then
		echo "TRIAL $name alone: 0"
	else
		echo "TRIAL $name alone: not 0, so the case shows nothing of the script's own"
		bad=1
	fi
}

ask hash-first-line red 'turns checks off for the whole file' a.sh '#!/bin/sh\n# shellcheck source=./a#b disable=SC2086\necho $1\n'
alone hash-first-line a.sh
ask hash-all red 'turns off all checks' a.sh '#!/bin/sh\ntrue\n# shellcheck source=./a#b disable=all\necho $1\n'
alone hash-all a.sh
ask bash5 red 'SC2086' bin/publish '#!/usr/bin/env bash5\necho $1\n'
ask bash5-good green '1 by their first line' bin/publish '#!/usr/bin/env bash5\necho "$1"\n'
ask zsh-by-its-line green 'is not judged' bin/publish '#!/bin/zsh\necho $1\n'
ask zsh-by-its-ending red 'SC1071' a.sh '#!/bin/zsh\necho $1\n'
ask stray-brace red 'SC1089' a.sh '#!/bin/sh\ntrue\n}\necho $1\n'
# Why that code cannot be off, which the build refuses: with it held back, the unread script passes.
alone stray-brace a.sh --exclude=SC1089

exit "$bad"
