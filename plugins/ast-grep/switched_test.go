package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ignored are files of every form of ast-grep-ignore tried on ast-grep 0.51.0, obeyed and not. Each calls eval, which
// one rule reports.
var ignored = []struct{ name, language, src string }{
	{"a.js", "javascript", `eval(1) // ast-grep-ignore
eval(2)
eval(3)
// ast-grep-ignore
eval(4)
eval(5)
// ast-grep-ignore: no-alert
eval(6)
/* ast-grep-ignore: no-eval, no-alert */
eval(7)
// why ast-grep-ignore
eval(8)
const s = "// ast-grep-ignore"
eval(9)
// ast-grep-ignore

eval(10)
// ast-grep-ignore
if (x) {
  eval(11)
}
// ast-grep-ignore because
eval(12)
//ast-grep-ignore:no-eval
eval(13)
eval(14) // ast-grep-ignore: no-eval
eval(15)
const t = ` + "`" + `
// ast-grep-ignore` + "`" + `; eval(16)
eval(17)
`},
	{"f.js", "javascript", "s.replace(/`/g, \"\")\n// ast-grep-ignore\neval(1)\nx.split(/\"/) // ast-grep-ignore \"why\"\neval(2) // ast-grep-ignore \"why\"\nx.split(/\"/); eval(3) // ast-grep-ignore \"why\"\neval(4)\nt.replace(/`/g, \"\")\n"},
	{"g.js", "javascript", "\ufeff// ast-grep-ignore\n\neval(1)\neval(2)\n"},
	{"b.js", "javascript", "// ast-grep-ignore\n\neval(1)\neval(2)\n"},
	{"c.js", "javascript", "// ast-grep-ignore: no-alert\n\neval(1)\n"},
	{"d.js", "javascript", "// a\n// ast-grep-ignore\nfoo()\neval(1)\n"},
	{"e.js", "javascript", "// ast-grep-ignore\neval(1)\neval(2)\n"},
	{"p.py", "python", "eval(1)  # ast-grep-ignore\n# ast-grep-ignore\neval(2)\neval(3)\ns = \"# ast-grep-ignore\"\neval(4)\n\"\"\"\n# ast-grep-ignore\"\"\"\neval(5)\n"},
	// Two marks in one comment, on one line and on two.
	{"h.js", "javascript", "eval(1)\n// ast-grep-ignore // ast-grep-ignore: no-alert\neval(2)\neval(3)\n"},
	{"i.js", "javascript", "eval(1)\n// ast-grep-ignore: no-alert, // ast-grep-ignore, no-eval\neval(2)\neval(3)\n"},
	{"j.js", "javascript", "eval(1)\n// ast-grep-ignore: no-eval // ast-grep-ignore: no-alert\neval(2)\neval(3)\n"},
	{"k.js", "javascript", "eval(1)\n/* ast-grep-ignore: no-eval\n/* ast-grep-ignore: no-alert */ eval(2)\neval(3)\n"},
	{"l.js", "javascript", "eval(1)\n/* ast-grep-ignore: no-alert,\n/* ast-grep-ignore, no-eval */ eval(2)\neval(3)\n"},
	{"m.js", "javascript", "eval(1)\n/* ast-grep-ignore\n/* ast-grep-ignore: no-alert */ eval(2)\neval(3)\n"},
}

// wider are the lines listed as switched off that the tool still reports: a mark's list ends where the next mark
// starts, and what is left of it names no rule, which is every rule. A mark inside another is listed too.
var wider = map[string][]int{"h.js": {3}, "k.js": {3}, "l.js": {4}, "m.js": {3}}

// inStrings are the lines a mark inside a string is listed over, and silences none of.
var inStrings = map[string][]int{"a.js": {29, 30}, "p.py": {9}}

// TestCommentsCoverWhatAstGrepSilences holds comments to the pinned ast-grep: a line it reports with the word spoiled
// is silenced with the word whole exactly when a listed comment of the rule, or of every rule, covers it. A line of
// inStrings is listed and not silenced.
func TestCommentsCoverWhatAstGrepSilences(t *testing.T) {
	tool := pinnedAstGrep(t)
	for _, one := range ignored {
		lines := func(src string) []int {
			dir := t.TempDir()
			for name, text := range map[string]string{
				"rules.yml": "id: no-eval\nlanguage: " + one.language + "\nseverity: error\nrule: {pattern: eval($A)}\n",
				one.name:    src,
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			r := tool.Dir(dir).Env("PWD="+dir).Run("scan", "--rule", "rules.yml", "--json=compact", one.name)
			var found []struct {
				Range struct{ Start struct{ Line int } }
			}
			if err := json.NewDecoder(strings.NewReader(r.Out())).Decode(&found); err != nil {
				t.Fatalf("%s: %v: %s", one.name, err, r.Out())
			}
			var out []int
			for _, f := range found {
				out = append(out, f.Range.Start.Line+1)
			}
			return out
		}
		all, left := lines(strings.ReplaceAll(one.src, ignoreWord, "ast-grep-ignorX")), lines(one.src)
		got, err := merger{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: one.name, Data: wire.Bytes{Data: []byte(one.src)}}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(all) == 0 {
			t.Fatalf("%s: no match without its comments", one.name)
		}
		for _, line := range all {
			listed := slices.ContainsFunc(got.Comments, func(c wire.Comment) bool {
				return c.Line <= line && line <= c.EndLine && (len(c.Keys) == 0 || slices.Contains(c.Keys, "no-eval"))
			})
			silenced := !slices.Contains(left, line)
			if slices.Contains(inStrings[one.name], line) {
				if silenced || !listed {
					t.Errorf("%s line %d: a mark in a string: silenced %v, listed %v", one.name, line, silenced, listed)
				}
				continue
			}
			if slices.Contains(wider[one.name], line) {
				if silenced || !listed {
					t.Errorf("%s line %d: listed wider: silenced %v, listed %v", one.name, line, silenced, listed)
				}
				continue
			}
			if silenced != listed {
				t.Errorf("%s line %d: the tool silences it %v, a listed comment covers it %v", one.name, line, silenced, listed)
			}
		}
	}
}

func entryOf(key, rule string, off bool, files, exempt []string) wire.BuildEntry {
	return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Off: off, Rules: []string{rule}}, Files: files, Exempt: exempt}
}

func reportOf(report, root string, packages []wire.BuildPackage) (wire.ReportResponse, error) {
	return merger{}.Report(wire.ReportRequest{Report: wire.File{Path: "r.json", Data: wire.Bytes{Data: []byte(report)}}, Root: root, Packages: packages})
}

// TestReportCountsByRuleAndFile counts a report: two matches of a rule in one file, paths written from the root and
// absolute below it, the deepest package's entries alone, their files and exempt globs, an entry switched off, and a
// rule no entry names.
func TestReportCountsByRuleAndFile(t *testing.T) {
	var matched []string
	for _, m := range [][2]string{
		{"a", "x.js"}, {"a", "/w/p/x.js"}, {"a", `sub\y.js`}, {"a", "sub/gen.js"},
		{"b", "x.js"}, {"b", "cmd/z.js"}, {"c", "x.js"}, {"nosuch", "x.js"},
	} {
		matched = append(matched, fmt.Sprintf(`{"ruleId":%q,"file":%q}`, m[0], m[1]))
	}
	got, err := reportOf("["+strings.Join(matched, ",")+"]\n", "/w/p", []wire.BuildPackage{
		{Folder: "", Entries: []wire.BuildEntry{
			entryOf("a", "one.a", false, nil, nil),
			entryOf("b", "one.b", false, []string{"cmd/**"}, nil),
			entryOf("c", "one.c", true, nil, nil),
		}},
		{Folder: "sub", Entries: []wire.BuildEntry{entryOf("a", "one.sub", false, nil, []string{"**/{gen,old}.js"})}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var counts []string
	for _, c := range got.Counts {
		counts = append(counts, fmt.Sprintf("%s %s %d", c.Rule, c.Path, c.Count))
	}
	slices.Sort(counts)
	if want := []string{"one.a x.js 2", "one.b cmd/z.js 1", "one.sub sub/y.js 1"}; !slices.Equal(counts, want) {
		t.Errorf("counts %q, want %q", counts, want)
	}
	if !slices.Equal(got.Unknown, []string{"nosuch"}) {
		t.Errorf("unknown %q, want nosuch alone", got.Unknown)
	}
}

// TestReportRefusesWhatIsNoReport holds each refusal of a report that cannot be counted.
func TestReportRefusesWhatIsNoReport(t *testing.T) {
	for name, report := range map[string]string{
		"empty":          "",
		"not a list":     `{}`,
		"null":           `null`,
		"text after":     `[] 2 errors`,
		"no rule":        `[{"file":"a.js"}]`,
		"above the root": `[{"ruleId":"a","file":"../a.js"}]`,
		"another root":   `[{"ruleId":"a","file":"/else/a.js"}]`,
	} {
		if got, err := reportOf(report, "/w/p", nil); err == nil {
			t.Errorf("%s: answered %+v", name, got)
		}
	}
	if got, err := reportOf(`[]`, "/w/p", nil); err != nil || len(got.Counts) != 0 {
		t.Errorf("a report of no matches: %+v, %v", got, err)
	}
}

// TestCommentsKeepTheirTextInTheContractsBound holds a long comment to the bound: past it, the answer for every file of
// the request is refused.
func TestCommentsKeepTheirTextInTheContractsBound(t *testing.T) {
	src := "// ast-grep-ignore " + strings.Repeat("é", textBound) + "\n"
	got, err := merger{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.js", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 1 {
		t.Fatalf("%d comments", len(got.Comments))
	}
	if text := got.Comments[0].Text; len(text) > textBound || len(text) < textBound-1 || !utf8.ValidString(text) {
		t.Errorf("%d bytes of text", len(text))
	}
}

// TestCommentsAreHandedNoSecrets holds comments.files to name no pattern that a file of secrets matches.
func TestCommentsAreHandedNoSecrets(t *testing.T) {
	named, _ := manifest(t)["comments"].(map[string]any)["files"].([]any)
	for _, f := range named {
		for _, secret := range []string{".env", "tls.key", "tls.pem", "ca.crt", "ca.cer", "krb5.keytab", "host.ktab", "site.pfx", "site.p12"} {
			if ok, err := path.Match(strings.TrimPrefix(fmt.Sprint(f), "**/"), secret); err != nil || ok {
				t.Errorf("comments.files names %q, which takes %s: %v", f, secret, err)
			}
		}
	}
}

// TestManifestHandsCommentsTheFilesTheyAreReadIn holds the manifest's comments.files to the extensions Comments reads:
// each is matched by a pattern, and each pattern matches one. A manifest takes 64 patterns at most, so some patterns
// hold a wildcard; a file one of them takes beyond those extensions is read as holding no comment.
func TestManifestHandsCommentsTheFilesTheyAreReadIn(t *testing.T) {
	named, _ := manifest(t)["comments"].(map[string]any)["files"].([]any)
	if len(named) > 64 {
		t.Errorf("comments.files holds %d patterns, and a manifest takes 64", len(named))
	}
	read := map[string]bool{}
	for _, f := range named {
		pattern, deep := strings.CutPrefix(fmt.Sprint(f), "**/")
		if !deep || strings.ContainsAny(pattern, `[]{}\`) {
			t.Errorf("comments.files names %q: gragas reads *, ? and ** alone, and a file at any depth starts with **/", f)
		}
		taken := false
		for ext := range syntaxes {
			if ok, err := path.Match(pattern, "a"+ext); err == nil && ok {
				read[ext], taken = true, true
			}
		}
		if !taken {
			t.Errorf("comments.files names %q, which takes no file Comments reads", f)
		}
	}
	for ext := range syntaxes {
		if !read[ext] {
			t.Errorf("Comments reads %s, and comments.files takes no such file", ext)
		}
	}
	if got := ignoresOf("a.cf", "// ast-grep-ignore\n"); len(got) != 0 {
		t.Errorf("a file of no language holds %d comments", len(got))
	}
}

// TestCommentsOfAFileAreNoLongerThanIt holds the texts of a file's marks together to the file, however many marks share
// one end: repeated to each end they outgrow what a call may answer. Every mark is still listed.
func TestCommentsOfAFileAreNoLongerThanIt(t *testing.T) {
	const marks = 2000
	for name, src := range map[string]string{
		"a block never closed": strings.Repeat("/* ast-grep-ignore\n", marks),
		"a block closed once":  strings.Repeat("/* ast-grep-ignore\n", marks) + "*/\n",
		"one line":             strings.Repeat("// ast-grep-ignore ", marks) + "\n",
	} {
		got := ignoresOf("a.js", src)
		held := 0
		for _, c := range got {
			held += len(c.Text)
		}
		if len(got) != marks || held > len(src) {
			t.Errorf("%s: %d marks of %d, %d bytes of text for %d of source", name, len(got), marks, held, len(src))
		}
	}
}

// TestCommentsStayWithinTheContract holds a comment to the contract's bounds: one past them refuses the answer for every
// file of the request. Past a bound of its keys it is listed with none, for every rule.
func TestCommentsStayWithinTheContract(t *testing.T) {
	read := func(src string) []wire.Comment {
		t.Helper()
		got, err := merger{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.js", Data: wire.Bytes{Data: []byte(src)}}}})
		if err != nil {
			t.Fatal(err)
		}
		return got.Comments
	}
	for why, names := range map[string]string{
		"1025 names":          strings.Repeat("a,", 1025),
		"a name of 513 bytes": strings.Repeat("a", 513),
	} {
		got := read("// ast-grep-ignore: " + names + "\n")
		if len(got) != 1 || len(got[0].Keys) != 0 {
			t.Errorf("%s: %d comments, keys %d", why, len(got), len(got[0].Keys))
		}
	}
	if got := read("// ast-grep-ignore: " + strings.Repeat("a,", 1024) + "\n"); len(got) != 1 || len(got[0].Keys) != 1024 {
		t.Errorf("1024 names: %d comments", len(got))
	}
	got := read("// ast-grep-ignore: " + "a // \xff" + strings.Repeat("x", textBound) + "\n")
	if len(got) != 1 {
		t.Fatalf("%d comments", len(got))
	}
	if sent, err := json.Marshal(got[0].Text); err != nil || len(sent)-2 > textBound {
		t.Errorf("a bad byte: %d bytes sent, %v", len(sent)-2, err)
	}
}

// TestCommentsAreAloneOnlyWhereBlanksStandBeforeThem holds what each of two marks of a line covers.
func TestCommentsAreAloneOnlyWhereBlanksStandBeforeThem(t *testing.T) {
	var got [][2]int
	for _, c := range ignoresOf("a.js", "x\n  \t /* ast-grep-ignore */ /* ast-grep-ignore */\nfoo() // ast-grep-ignore\n    // ast-grep-ignore\n") {
		got = append(got, [2]int{c.Line, c.EndLine})
	}
	if want := [][2]int{{2, 3}, {2, 2}, {3, 3}, {4, 5}}; !slices.Equal(got, want) {
		t.Errorf("lines %v, want %v", got, want)
	}
}
