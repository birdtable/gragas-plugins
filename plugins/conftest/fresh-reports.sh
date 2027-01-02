red() { printf 'conftest: %%s %%s\n' "$1" "$2" >&2; exit 1; }
[ -d reports ] && [ ! -L reports ] && [ ! -e reports/.git ] && [ ! -L reports/.git ] || red reports 'is no folder of the project itself'
git ls-files -z >"$lists/tracked" || red git 'did not list the files'
git ls-files -z --others --exclude-standard -- .%[2]s >"$lists/others" || red git 'did not list the files'
: >"$lists/now"
for report in %[1]s; do
	[ -f "$report" ] && [ ! -L "$report" ] && [ -s "$report" ] || red "$report" 'is not there as a file with something in it'
	tracked=0
	git ls-files --error-unmatch -- ":(icase)$report" >/dev/null 2>&1 || tracked=$?
	[ "$tracked" = 1 ] || red "$report" 'is in git, or git could not say, and a report in git proves nothing'
	late=$(find "$report" -newer "$lists/now") || red "$report" 'cannot be read'
	[ -z "$late" ] || red "$report" 'is dated later than now'
	newer=$(cat "$lists/tracked" "$lists/others" |
		xargs -0 sh -c 'for n; do set -- "$@" "./$n"; shift; done; find "$@" -prune -newer "$0"' "$report") ||
		red "$report" 'cannot be held against every file: one is gone or cannot be read'
	[ -z "$newer" ] || red "$report" "is older than ${newer%%%%"$nl"*}: run the tests again"
done
