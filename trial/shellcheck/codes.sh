# gragas rules: SC2086=error
# shellcheck shell=sh
first=''
second='--norc --extended-analysis=full --severity=style --include=SC2086,SC1070,SC1071,SC1072,SC1073,SC1088,SC1089'
set -eu
unset SHELLCHECK_OPTS
die() {
	printf 'shellcheck: %s\n' "$*" >&2
	exit 1
}
version=$(shellcheck --version) || die 'shellcheck did not start'
case $version in
*'version: 0.12.'*) ;;
*) die 'this run takes shellcheck 0.12' ;;
esac
# Which release of it runs is printed below: the minor is held, not the release.
version=${version#*version: }
version=${version%%[!0-9.]*}
top=$(git rev-parse --show-toplevel) || die 'git did not find the repository'
cd "$top"
work=$(mktemp -d) || die 'no folder for the run was made'
trap 'rm -rf "$work"' EXIT
git ls-files -z >"$work/tracked" || die 'git did not list the tracked files'
[ -s "$work/tracked" ] || die 'git tracks no file'
: >"$work/files"
: >"$work/ending"
: >"$work/line"
# The shell a first line names, read as shellcheck reads it, for each file that has one.
cat >"$work/first.awk" <<'AWK'
function base(path) { sub(/.*\//, "", path); return path }
BEGIN { for (k = 1; k < ARGC; k++) at[ARGV[k]] = k }
FNR == 1 {
	s = $0
	sub(/^\357\273\277/, "", s)
	sub(/\r$/, "", s)
	if (s ~ /^#!/) {
		sub(/^#![ \t]*/, "", s)
		n = split(s, w, /[ \t]+/)
		i = 1
		b = base(w[1])
		if (b == "busybox" && n > 1) {
			b = base(w[2])
		} else if (b == "env") {
			for (i = 2; i <= n; i++) {
				if (w[i] == "-u" || w[i] == "-C" || w[i] == "--unset" || w[i] == "--chdir") { i++; continue }
				sub(/^(-S|--split-string=)/, "", w[i])
				if (w[i] != "" && w[i] !~ /^-/ && w[i] !~ /=/) break
			}
			b = i <= n ? base(w[i]) : ""
			if (b == "busybox" && i < n) b = base(w[i + 1])
		}
		if (b ~ /^(sh|bash|dash|ash|bats|ksh|ksh88|ksh93|oksh|busybox)[0-9.-]*$/) print at[FILENAME], "take", b
		else if (b ~ /^(zsh|fish|csh)[0-9.-]*$/) print at[FILENAME], "pass", b
		else if (b ~ /sh[0-9.-]*$/) print at[FILENAME], "unknown", b
	}
	nextfile
}
AWK
# Sorts the tracked files into those taken by their ending and by their first line.
cat >"$work/pick.sh" <<'PICK'
work=$1
shift
for f in "$@"; do
	shift
	f=./$f
	# The built script is not a file of the project's: the lock holds it, and an optional check would find it.
	[ "$f" != ./.gragas/presets/shellcheck/run.sh ] || continue
	if [ -L "$f" ] || [ -d "$f" ]; then
		continue
	fi
	if [ ! -f "$f" ] || [ ! -r "$f" ]; then
		printf 'shellcheck: %s was not read\n' "$f" >&2
		exit 1
	fi
	case $f in
	*.[sS][hH] | *.[bB][aA][sS][hH] | *.[bB][aA][tT][sS] | *.[dD][aA][sS][hH] | *.[kK][sS][hH] | *.envrc)
		printf '%s\0' "$f" >>"$work/files"
		echo >>"$work/ending"
		;;
	*) set -- "$@" "$f" ;;
	esac
done
[ "$#" -gt 0 ] || exit 0
LC_ALL=C awk -f "$work/first.awk" "$@" >"$work/kinds" || exit 1
while read -r at kind shell; do
	eval "f=\${$at}"
	case $kind in
	take)
		printf '%s\0' "$f" >>"$work/files"
		echo >>"$work/line"
		;;
	pass) printf 'shellcheck: %s is not judged: shellcheck reads no %s\n' "$f" "$shell" ;;
	*)
		printf 'shellcheck: %s names the shell %s, which this run does not judge\n' "$f" "$shell"
		echo >>"$work/red"
		;;
	esac
done <"$work/kinds"
PICK
: >"$work/red"
xargs -0 sh "$work/pick.sh" "$work" <"$work/tracked" || die 'a tracked file was not read'
by_ending=$(wc -l <"$work/ending")
by_line=$(wc -l <"$work/line")
printf 'shellcheck %s: %d files taken by their ending, %d by their first line\n' "$version" "$by_ending" "$by_line"
# The built script is itself a file that asks for this run, so a project may have no other shell file: that is green.
if [ ! -s "$work/files" ]; then
	[ ! -s "$work/red" ] || exit 1
	printf 'shellcheck: no shell file to judge\n'
	exit 0
fi
# A comment that turns checks off for a whole file, or every check for a command.
cat >"$work/off.awk" <<'AWK'
FNR == 1 { started = 0 }
{
	s = $0
	if (FNR == 1) sub(/^\357\273\277/, "", s)
	sub(/\r$/, "", s)
	if (s !~ /^([ \t]|\302\240)*(#.*|\\)?$/) started = 1
	if (match(s, /#([ \t]|\302\240)*shellcheck([ \t]|\302\240)+/)) {
		rest = substr(s, RSTART + RLENGTH)
		while (match(rest, /disable=("[^"]*"|'[^']*'|[A-Za-z0-9,-]*)/)) {
			value = substr(rest, RSTART + 8, RLENGTH - 8)
			rest = substr(rest, RSTART + RLENGTH)
			gsub(/["']/, "", value)
			if (!started) print FILENAME ":" FNR ": disable=" value " turns checks off for the whole file"
			else if (value ~ /all|-/) print FILENAME ":" FNR ": disable=" value " turns off all checks, or a range of them"
		}
	}
}
AWK
LC_ALL=C xargs -0 awk -f "$work/off.awk" <"$work/files" >"$work/off" || die 'a shell file was not read'
if [ -s "$work/off" ]; then
	cat "$work/off"
	echo >>"$work/red"
fi
for flags in "$first" "$second"; do
	[ -n "$flags" ] || continue
	# shellcheck disable=SC2086
	xargs -0 shellcheck $flags -- <"$work/files" || echo >>"$work/red"
done
[ ! -s "$work/red" ] || exit 1
