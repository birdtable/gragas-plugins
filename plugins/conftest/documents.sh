ends=$(printf '%s\n' "$@" | LC_ALL=C awk -v BINMODE=3 '
	function red(at, why) { printf "conftest: %s:%d: %s\n", name, at, why | "cat >&2"; bad = 1; exit 1 }
	function mixed(at) { red(at, "the file mixes line ends, and Conftest would leave a document unread: end every line alike") }
	function over() {
		if (before == first) return
		if (before) mixed(lines)
		print lines " " name
	}
	BEGIN {
		while ((getline f <"-") > 0) {
			if (f !~ /\.ya?ml$/) continue
			if ((getline x <f) >= 0) ARGV[ARGC++] = f
			close(f)
		}
	}
	FNR == 1 {
		over()
		name = FILENAME
		content = ended = 0
		if (/^\377\376/ || /^\376\377/) red(1, "the file is UTF-16, which Conftest does not split into documents: save it as UTF-8")
		sub(/^\357\273\277/, "")
	}
	{
		lines = FNR
		cr = sub(/\r$/, "")
		if (FNR == 1) first = cr
		else if (before != first) mixed(FNR - 1)
		before = cr
		if (index($0, "\r")) red(FNR, "a CR alone ends a line here, and Conftest would leave a document unread: end every line alike")
		if (index($0, "\302\205") || index($0, "\342\200\250") || index($0, "\342\200\251"))
			red(FNR, "a Unicode line end stands here, and Conftest would leave a document unread: write it as an escape")
	}
	/^---./ && content { red(FNR, "Conftest sees no new document at this line: write a bare --- alone on its line") }
	/^---$/ { content = 1; ended = 0; next }
	/^\.\.\.([ \t]|$)/ { ended = 1; next }
	!/^[ \t]*(#|$)/ {
		if (ended) red(FNR, "Conftest would leave this document unread: write a bare --- on the line before it")
		content = 1
	}
	END { if (!bad) over() }
	' /dev/null) || exit 1
for end in $ends; do
	[ -n "$(tail -c 1 "${end#* }")" ] ||
		{ printf 'conftest: %s:%s: the file mixes line ends: end every line alike\n' "${end#* }" "${end%% *}" >&2; exit 1; }
done
