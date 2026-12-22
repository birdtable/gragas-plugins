#!/bin/sh
# sh gate/home-paths.sh <folder> <names file> (task home-paths): no commit past origin/main adds an
# absolute home path with an account name, in a line or in its message. Every commit is read, not only
# the end state: a line added and later removed is still public. The forms are /home/<name> and
# /Users/<name>, and the Windows one, a drive and Users or \Users, with one backslash, more or forward
# slashes. A name starts with a letter, a digit, _ or a byte past ASCII, so a placeholder (<name>,
# $USER, ...) is none. A made-up name passes when <names file> lists it, one to a line.
# A refusal names the file and the line and never the name: a public CI log would repeat it.
set -eu
dir="${1:?usage: sh gate/home-paths.sh <folder> <names file>}"
names="${2:?the names file}"
[ -f "$names" ] || { echo "home-paths: $names is not a file" >&2; exit 2; }
if git -C "$dir" rev-parse -q --verify refs/remotes/origin/main >/dev/null; then range=origin/main..HEAD; else range=HEAD; fi

work="$(mktemp -d "${TMPDIR:-/tmp}/gragas-plugins-home-paths.XXXXXX")"
trap 'rm -f "$work/commits" "$work/text" "$work/found"; rmdir "$work"' EXIT

# Reads a commit's message (mode=message) or its patch with no context lines (mode=patch), and prints
# the place of each line that holds a path with a name that is not listed.
cat_found() {
	LC_ALL=C awk -v mode="$1" -v commit="$2" -v names="$names" '
	BEGIN {
		while ((got = (getline l < names)) > 0) {
			sub(/\r$/, "", l)
			if (l != "" && l !~ /^#/) listed[l] = 1
		}
		if (got < 0) { failed = 1; exit 2 }
		form = "(/(home|Users)/|[A-Za-z]:[\\\\/]+[Uu][Ss][Ee][Rr][Ss][\\\\/]+|\\\\+Users\\\\+)[A-Za-z0-9_\200-\377][A-Za-z0-9_.\200-\377-]*"
	}
	function holds(s,    m) {
		while (match(s, form)) {
			m = substr(s, RSTART, RLENGTH)
			s = substr(s, RSTART + RLENGTH)
			sub(/^.*[\\\/]/, "", m)
			sub(/\.+$/, "", m)
			# U+2000 to U+203F, the ellipsis among them, is punctuation and starts no name.
			if (m != "" && index(m, "\342\200") != 1 && !(m in listed)) return 1
		}
		return 0
	}
	mode == "message" { if (holds($0)) print "the message of commit " commit ", line " NR; next }
	old > 0 || new > 0 {
		c = substr($0, 1, 1)
		if (c == "-") old--
		else if (c == "+") { if (holds(substr($0, 2))) print file ":" line " in commit " commit; line++; new-- }
		next
	}
	/^\+\+\+ / { file = substr($0, 5); sub(/\t$/, "", file); sub(/^b\//, "", file); next }
	/^@@ / {
		split($2, a, ","); old = (2 in a) ? a[2] + 0 : 1
		n = split($3, b, ","); line = substr(b[1], 2) + 0; new = (n > 1) ? b[2] + 0 : 1
		delete a; delete b
	}
	END { if (failed) exit 2 }
	' "$work/text"
}

git -C "$dir" rev-list --reverse "$range" -- >"$work/commits"
: >"$work/found"
while read -r commit; do
	short="$(git -C "$dir" rev-parse --short=12 "$commit")"
	git -C "$dir" log -1 --no-show-signature --format=%B "$commit" -- >"$work/text"
	cat_found message "$short" >>"$work/found"
	# --text and --no-textconv: a .gitattributes that marks a file -diff or names a textconv hides
	# nothing. A merge is read against its first parent, so what only its resolution adds is read too.
	git -C "$dir" -c core.quotePath=false log -1 --no-show-signature --format= --patch --unified=0 --inter-hunk-context=0 \
		--text --no-textconv --no-ext-diff --no-color --no-renames --diff-merges=first-parent \
		--src-prefix=a/ --dst-prefix=b/ "$commit" -- >"$work/text"
	cat_found patch "$short" >>"$work/found"
done <"$work/commits"

[ -s "$work/found" ] || exit 0
while IFS= read -r place; do
	echo "home-paths: $place holds a home path with an account name" >&2
done <"$work/found"
echo "home-paths: take it out of every commit of the push, or write a made-up name that $names lists" >&2
exit 1
