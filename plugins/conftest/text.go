package main

import (
	"bytes"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A policy whose options read its files by their lines gets them in one JSON document of ours, since Conftest 0.71.1's
// own reader of lines crashes on a line ending in a backslash. The document is a list, and Conftest hands a policy
// each of its items as one item of the input, whose path is the document's and whose contents are {"path", "contents"}.
// A binary file, one with a NUL byte, is {"path", "binary": true}. A byte that is not UTF-8 is U+FFFD, and its file
// says "not_utf8": true. The script writes the document in a project, and the plugin in a proof: the two are one text.
const (
	readLines      = "lines"
	textName       = "gragas-text.json"
	placedDocument = ".gragas-conftest/" + textName
)

// textHead is the project's run from git's list of the files read by their lines up to the document. wc gives each
// file's size, and awk holds what it read to it, so a file read in part ends the run red. macOS's awk cuts a line at a
// NUL byte, so a file that git takes for no text, and a link, is searched for one first.
func textHead(patterns []string) string {
	return `[ -n "$texts" ] || { echo 'conftest: git names no file of the policies that read lines' >&2; exit 1; }
nl='
'
case "$nl$texts" in *"$nl\""*) echo 'conftest: git quotes a file name, which is not judged' >&2; exit 1 ;; esac
eol=$(` + strings.Replace(listed, "ls-files", "ls-files --eol", 1) + pathspecs(patterns) + `)
texts=$(printf '%s\n' "$texts" | sed 's,^,./,')
IFS=$nl
set -- $texts
for n; do
	[ ! -d "$n" ] || { printf 'conftest: %s is a folder, which is not judged\n' "$n" >&2; exit 1; }
done
` + textDocument
}

const textDocument = `odd=$(printf '%s\n' "$eol" | awk -F '\t' '$1 ~ /w\/-text/ { print "./" $2 }')
for n; do
	[ ! -h "$n" ] || odd="$odd$nl$n"
done
binaries=
for n in $odd; do
	[ "$(LC_ALL=C tr -dc '\000' <"$n" | wc -c)" -eq 0 ] || binaries="$binaries$n$nl"
done
sizes=$(LC_ALL=C wc -c "$@") || { echo 'conftest: a file read by its lines was not read' >&2; exit 1; }
{ printf '%s\n' "$#" "$@"; printf '%s\n' $binaries ''; printf '%s\n' "$sizes"; } | LC_ALL=C awk -v BINMODE=3 '
	function red(why) { printf "conftest: %s: %s\n", name, why | "cat >&2"; exit 1 }
	function add(s) { part[++parts] = s }
	function within(s, at, low, high,   o) { o = ord[substr(s, at, 1)] + 0; return o >= low && o <= high }
	# A line of printable ASCII and tabs, which is most of code, is cut at what is escaped, far faster than by its bytes.
	function simply(s,   x, y, z, i, j, k, nx, ny, nz) {
		nx = split(s, x, /\\/)
		for (i = 1; i <= nx; i++) {
			if (i > 1) add("\\\\")
			ny = split(x[i], y, /"/)
			for (j = 1; j <= ny; j++) {
				if (j > 1) add("\\\"")
				nz = split(y[j], z, /\t/)
				for (k = 1; k <= nz; k++) { if (k > 1) add("\\t"); add(z[k]) }
			}
		}
	}
	# macOS awk measures a whole string at each substr, so a long line is halved until its parts are short. A cut does
	# not fall inside a character: it steps back over at most the three bytes that follow a first one.
	function escaped(s,   n, cut, k) {
		n = length(s)
		if (n <= 4096) { piece(s, n); return }
		cut = int(n / 2)
		for (k = 0; k < 4 && within(s, cut + 1 - k, 128, 191); k++) ;
		if (k < 4) cut -= k
		escaped(substr(s, 1, cut))
		escaped(substr(s, cut + 1))
	}
	function piece(s, n,   i, j, c, o, more, ok, b) {
		if (s !~ /[^ -~]|["\\]/) { add(s); return }
		if (s !~ /[^ -~\t]/) { simply(s); return }
		for (i = 1; i <= n; i++) {
			c = substr(s, i, 1)
			o = ord[c] + 0
			if (c == "\"" || c == "\\") c = "\\" c
			else if (c == "\t") c = "\\t"
			else if (c == "\r") c = "\\r"
			else if (c == "\n") c = "\\n"
			else if (o < 32) c = sprintf("\\u%04x", o)
			else if (o > 127) {
				more = o >= 194 && o <= 223 ? 1 : o >= 224 && o <= 239 ? 2 : o >= 240 && o <= 244 ? 3 : 0
				ok = more && within(s, i + 1, o == 224 ? 160 : o == 240 ? 144 : 128, o == 237 ? 159 : o == 244 ? 143 : 191)
				for (j = 2; j <= more; j++) ok = ok && within(s, i + j, 128, 191)
				if (ok) { c = substr(s, i, more + 1); i += more }
				else { c = "\357\277\275"; foreign = 1 }
			}
			b = b c
			if (length(b) > 400) { add(b); b = "" }
		}
		add(b)
	}
	function joined(   i, s) { for (i = 1; i <= parts; i++) s = s part[i]; parts = 0; return s }
	function one(size, comma,   line, got, sum, lines, path, i) {
		parts = foreign = 0
		escaped(name)
		path = joined()
		if (name in binary) { printf "{\"path\":\"%s\",\"binary\":true}%s\n", path, comma; return }
		while ((got = (getline line <name)) > 0) {
			if (lines++) add("\\n")
			sum += length(line) + 1
			escaped(line)
		}
		if (got < 0) red("was not read")
		close(name)
		if (sum == size) { if (lines) add("\\n") }
		else if (sum != size + 1) red("was read in part")
		if (foreign) printf "conftest: %s: holds bytes that are not UTF-8, each judged as U+FFFD\n", name | "cat >&2"
		printf "{\"path\":\"%s\",%s\"contents\":\"", path, foreign ? "\"not_utf8\":true," : ""
		for (i = 1; i <= parts; i++) printf "%s", part[i]
		printf "\"}%s\n", comma
	}
	BEGIN {
		for (i = 1; i < 256; i++) ord[sprintf("%c", i)] = i
		getline n
		for (i = 1; i <= n; i++) getline file[i]
		while ((getline f) > 0 && f != "") binary[f] = 1
		for (i = 1; i <= n; i++) { if ((getline) <= 0) { name = file[i]; red("has no size") } size[i] = $1 + 0 }
		print "["
		for (i = 1; i <= n; i++) { name = file[i]; one(size[i], i < n ? "," : "") }
		print "]"
	}
	' >"$lists/` + textName + `" || exit 1
[ "$(tail -n 1 "$lists/` + textName + `")" = ']' ] || { echo 'conftest: the text of the files was not written whole' >&2; exit 1; }
`

// quoted is s as the script's awk writes it between quotes, and whether a byte of it is not UTF-8.
func quoted(out *bytes.Buffer, s []byte) (foreign bool) {
	for len(s) > 0 {
		r, n := utf8.DecodeRune(s)
		switch {
		case r == '"' || r == '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case r == '\t':
			out.WriteString(`\t`)
		case r == '\r':
			out.WriteString(`\r`)
		case r == '\n':
			out.WriteString(`\n`)
		case r < ' ':
			fmt.Fprintf(out, `\u%04x`, r)
		default:
			// A byte that is no rune decodes as U+FFFD, one at a time.
			foreign = foreign || r == utf8.RuneError && n == 1
			out.WriteRune(r)
		}
		s = s[n:]
	}
	return foreign
}

// textOf is the document of the files, in the order git lists them.
func textOf(files []wire.File) []byte {
	files = slices.SortedFunc(slices.Values(files), func(a, b wire.File) int { return strings.Compare(a.Path, b.Path) })
	var out bytes.Buffer
	out.WriteString("[\n")
	for i, f := range files {
		out.WriteString(`{"path":"`)
		quoted(&out, []byte("./"+f.Path))
		out.WriteByte('"')
		data := []byte(f.Data.Text())
		if bytes.IndexByte(data, 0) >= 0 {
			out.WriteString(`,"binary":true}`)
		} else {
			var contents bytes.Buffer
			if quoted(&contents, data) {
				out.WriteString(`,"not_utf8":true`)
			}
			out.WriteString(`,"contents":"`)
			out.Write(contents.Bytes())
			out.WriteString(`"}`)
		}
		if i < len(files)-1 {
			out.WriteByte(',')
		}
		out.WriteByte('\n')
	}
	out.WriteString("]\n")
	return out.Bytes()
}

// fixtureReads is the reads of a proof's files, whose bytes the document holds: one a file, or, of more than a round
// holds, one a folder they lie in, which gives more than the files asked. A name a read would take for a pattern is
// refused.
func fixtureReads(fixtures []string) ([]wire.Step, error) {
	folders := []string{}
	for i, f := range fixtures {
		if !plain(f) || strings.ContainsAny(f, signs) {
			return nil, plugin.Refusedf(fmt.Sprintf("/body/fixtures/%d", i), "the fixture %q is not a plain path without %s", f, signs)
		}
		// path.Join leaves "*" alone for the root.
		if all := path.Join(path.Dir(f), "*"); !slices.Contains(folders, all) {
			folders = append(folders, all)
		}
	}
	// A round holds no more steps.
	const most = 16
	globs := fixtures
	if len(globs) > most {
		globs = folders
	}
	if len(globs) > most {
		return nil, plugin.Refusedf("/body/fixtures", "a policy that reads lines is proven over files in %d folders at most", most)
	}
	steps := []wire.Step{}
	for _, g := range globs {
		steps = append(steps, wire.Step{Read: &wire.Read{Glob: g}})
	}
	return steps, nil
}

// fixtureFiles is the fixtures as those reads gathered them.
func fixtureFiles(have []wire.Result, fixtures []string) ([]wire.File, error) {
	var out []wire.File
	for _, name := range fixtures {
		found := false
		for _, r := range have {
			if r.Kind != wire.KindRead || found {
				continue
			}
			for _, f := range r.Files {
				if f.Path == name {
					out, found = append(out, f), true
					break
				}
			}
		}
		if !found {
			return nil, plugin.Unreadablef("/have", "the fixture %s was asked for and not given", name)
		}
	}
	return out, nil
}
