#!/usr/bin/env bash
# The two newest report words: each tool writes its report by the README's line, and the built run.sh judges it.
set -u
root="$(cd "$(dirname "$0")/../.." && pwd)"
# Windows' RUNNER_TEMP starts with a drive letter, whose colon would cut PATH in two.
tmp=${RUNNER_TEMP:-/tmp}
command -v cygpath >/dev/null && tmp=$(cygpath -u "$tmp")
work="$(mktemp -d "$tmp/words.XXXXXX")"
built="$(mktemp -d "$tmp/built.XXXXXX")"
out=$built
command -v cygpath >/dev/null && out=$(cygpath -m "$built")
(cd "$root/plugins/conftest" && WORDS_OUT="$out" GOWORK=off go test -count=1 -run '^TestTrialWritesWords$' .) || exit 1
(cd "$work" && npm install --no-audit --no-fund dependency-cruiser@18.9.1 @avifen/agnix@0.69.0 >/dev/null) || exit 1
PATH="$work/node_modules/.bin:$PATH"
node --version
bad=0

# start <case> <policy>: a fresh project holding the built files, in git.
start() {
	name=$1
	mkdir -p "$work/$name/.gragas/presets/conftest" "$work/$name/reports" "$work/$name/src"
	cd "$work/$name" || exit 1
	cp "$built/$2"/* .gragas/presets/conftest/
	echo '{}' >package.json
	echo 'reports/' >.gitignore
	git init -q . && git add -A
}

# gate <exit code> <words the output holds>
gate() {
	git add -A
	sh .gragas/presets/conftest/run.sh >"$work/$name.log" 2>&1
	got=$?
	[ "$got" = 0 ] || got=1
	if [ "$got" = "$1" ] && grep -q -F -- "$2" "$work/$name.log"; then
		echo "TRIAL ok $name: $got"
	else
		echo "TRIAL WRONG $name: $got, wanted $1 $2"
		head -c 1500 "$work/$name.log"
		head -c 600 reports/*
		echo
		bad=1
	fi
}

depcruise_line() {
	depcruise src --output-type json --output-to reports/dependency-cruiser.json
	echo "depcruise ended $?"
}
agnix_line() {
	agnix --format json . >reports/agnix.json
	echo "agnix ended $?"
}
# without <file> <key path>: the report with that field taken out.
without() {
	node -e 'const fs = require("fs"); const [f, ...keys] = process.argv.slice(1); const r = JSON.parse(fs.readFileSync(f)); let at = r; for (const k of keys.slice(0, -1)) at = at[k]; delete at[keys.at(-1)]; fs.writeFileSync(f, JSON.stringify(r))' "$@"
}
cut() {
	head -c 40 "$1" >"$1.part" && mv "$1.part" "$1"
}

for case in good zero absent cut field; do
	start "depcruise-$case" modules_dependency_cruiser
	echo 'module.exports = {}' >.dependency-cruiser.js
	[ "$case" = zero ] || echo 'export const a = 1' >src/a.js
	git add -A
	report=reports/dependency-cruiser.json
	[ "$case" = absent ] || depcruise_line
	case $case in
	good) gate 0 '' ;;
	zero) gate 1 'no module was cruised' ;;
	absent) gate 1 'is not there' ;;
	cut) cut "$report" && gate 1 "report-dependency-cruiser.json" ;;
	field) without "$report" summary totalCruised && gate 1 'no module was cruised' ;;
	esac

	start "agnix-$case" files_agnix
	[ "$case" = zero ] || printf '# Project\n\nUse tabs.\n' >CLAUDE.md
	git add -A
	report=reports/agnix.json
	[ "$case" = absent ] || agnix_line
	case $case in
	good) gate 0 '' ;;
	zero) gate 1 'no file was checked' ;;
	absent) gate 1 'is not there' ;;
	cut) cut "$report" && gate 1 "report-agnix.json" ;;
	field) without "$report" files_checked && gate 1 'no file was checked' ;;
	esac
done

# A relative TMPDIR: GNU's mktemp answers it with a relative folder, and the script ends red on it.
start relative-tmpdir files_agnix
printf '# Project\n' >CLAUDE.md
printf 'reports/\nrel/\n' >.gitignore
git add -A
agnix_line
mkdir rel
if [ "$(uname)" = Darwin ]; then
	echo "TRIAL ok relative-tmpdir: macOS's mktemp takes no TMPDIR here, not asked"
else
	TMPDIR=rel gate 1 'set TMPDIR'
fi
exit "$bad"
