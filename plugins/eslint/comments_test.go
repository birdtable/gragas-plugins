package main

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCommentsListEveryFormThatSwitchesARuleOff: each row is a file and what is listed of it, as line-end keys. Risk: a
// rule switched off that nobody sees.
func TestCommentsListEveryFormThatSwitchesARuleOff(t *testing.T) {
	for name, c := range map[string]struct {
		src  string
		want []string
	}{
		"the whole file":            {"/* eslint-disable */\na\nb\n", []string{"1-3 []"}},
		"two rules with a reason":   {"/* eslint-disable no-var, 'eqeqeq' -- old code */\na\n", []string{"1-2 [no-var eqeqeq]"}},
		"ended by enable":           {"/* eslint-disable */\na\n/* eslint-enable */\nb\n", []string{"1-3 []"}},
		"enable of one of two":      {"/* eslint-disable a, b */\n/* eslint-enable a */\nx\n", []string{"1-3 [a b]"}},
		"enable of a rule, not all": {"/* eslint-disable */\n/* eslint-enable a */\nx\n", []string{"1-3 []"}},
		"enable in a string":        {"/* eslint-disable */\ns = \"/* eslint-enable */\"\nx\n", []string{"1-3 []"}},
		"the line":                  {"a // eslint-disable-line no-var\nb\n", []string{"1-1 [no-var]"}},
		"the line, as a block":      {"a /* eslint-disable-line */\nb\n", []string{"1-1 []"}},
		"a line block over two":     {"a /* eslint-disable-line\n*/\n", nil},
		"the next line":             {"// eslint-disable-next-line @typescript-eslint/no-explicit-any\nx\ny\n", []string{"1-2 [@typescript-eslint/no-explicit-any]"}},
		"the next line after block": {"/* eslint-disable-next-line\n  a */\nx\ny\n", []string{"1-3 [a]"}},
		"disable as a line comment": {"// eslint-disable\nx\n", nil},
		"a rule's setting":          {"x\n/* eslint no-var: off, curly: [2, \"multi\"], \"max-lines\": [\"error\", {\"max\": 9}] */\ny\n", []string{"2-3 [no-var curly max-lines]"}},
		"a global":                  {"/* global window */\n/* exported a */\n", []string{"1-2 [no-undef]", "2-2 [no-unused-vars]"}},
		"inside a string":           {"s = `\n// eslint-disable-line\n`\n", []string{"2-2 []"}},
		"after a quote of a regexp": {"s.split(/\"/) // eslint-disable-line x\n", []string{"1-1 [x]"}},
		"after a tick of a regexp":  {"s.replace(/`/g, \"\")\n/* eslint-disable */\n", []string{"2-2 []"}},
		"in JSX":                    {"<a>\n{/* eslint-disable-next-line */}\n<b/>\n</a>\n", []string{"2-3 []"}},
		"other line ends":           {"a\r/* eslint-disable-next-line */\u2028b\rc", []string{"2-3 []"}},
		"other words":               {"// eslintdisable\n/* eslint-env node */\n// see eslint-disable-line\n", nil},
		"an empty setting":          {"/* eslint */\n/* global */\n", nil},
		"a bracket ends a name":     {"/* eslint x: [2]no-var: 0 */\n", []string{"1-1 [x no-var]"}},
		"a doubled backslash":       {`/* eslint x: [2, "\\", "], no-var: 0, y: [2, "\\"z"] */`, []string{"1-1 []"}},
		"a value too long to read":  {"/* eslint-disable x," + strings.Repeat(" ", textLimit) + "y */\n", []string{"1-1 []"}},
		"a setting in braces":       {"/* eslint {no-var: 0} */\n", []string{"1-1 [no-var]"}},
		"an escaped quote":          {`/* eslint x: [2, "\""], no-var: 0 */`, []string{"1-1 [x no-var]"}},
		"a setting with no name":    {"/* eslint no-var */\n", []string{"1-1 []"}},
		"brackets that stay open":   {"/* eslint x: [2, no-var: 0 */\n", []string{"1-1 []"}},
		"a quote that stays open":   {"/* eslint x: 0, 'no-var: 0 */\n", []string{"1-1 []"}},
		"a regexp as an option":     {"/* eslint x: [2, /\"/], no-var: 0 */\n", []string{"1-1 []"}},
		"a \\v before the reason":   {"a // eslint-disable-line no-var\v-- old\n", []string{"1-1 [no-var]"}},
		"a quote inside a word":     {"/* eslint x: [2, don't], no-var: 0, y: [2, don't] */\n", []string{"1-1 []"}},
		"a regexp after a bracket":  {"/* eslint x: [2, [1] /[a/], no-var: 0, y: [2, [1] /a]/] */\n", []string{"1-1 []"}},
		"a U+0085 after a label":    {"/* eslint-disable no-var */\na\n/* eslint-enable\u0085 */\nb\n", []string{"1-4 [no-var]"}},
	} {
		got := commentsOf("a.ts", c.src)
		var said []string
		for _, m := range got {
			said = append(said, fmt.Sprintf("%d-%d %v", m.Line, m.EndLine, m.Keys))
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("%s: %q, want %q", name, said, c.want)
		}
	}
}

// TestCommentsReadSourceFilesAloneAndCutAKey: a file that is no source is not read, and a name longer than gragas
// takes is cut.
func TestCommentsReadSourceFilesAloneAndCutAKey(t *testing.T) {
	long := "/* eslint-disable " + strings.Repeat("é", 600) + " */\n"
	got, err := Eslint{}.Comments(wire.CommentsRequest{Files: []wire.File{
		{Path: "a.md", Data: wire.Bytes{Data: []byte("/* eslint-disable */")}},
		{Path: "b.TSX", Data: wire.Bytes{Data: []byte(long)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 1 || got.Comments[0].Path != "b.TSX" || len(got.Comments[0].Keys[0]) != keyLimit {
		t.Errorf("%+v", got.Comments)
	}
}

// TestCommentsStayWithinWhatGragasTakes: a longer text or more keys would refuse the answer for every file, so the
// text is cut at a whole letter, and a comment of more keys than gragas takes is listed as one of every rule.
func TestCommentsStayWithinWhatGragasTakes(t *testing.T) {
	got := commentsOf("a.js", "/* global "+strings.Repeat("é, ", 2000)+"*/\n/* eslint-disable "+strings.Repeat("a,", keysLimit+1)+" */\n")
	if len(got) != 2 || len(got[0].Text) > textLimit || len(got[0].Text) < textLimit-utf8.UTFMax || !utf8.ValidString(got[0].Text) || len(got[1].Keys) != 0 {
		t.Errorf("%d comments, text of %d bytes, %d keys", len(got), len(got[0].Text), len(got[len(got)-1].Keys))
	}
	// many openers that share one end: each text stops where the next comment starts, so all of them together are no
	// longer than the file
	for _, opener := range []string{"/*eslint a:0 ", "/*eslint-disable a,"} {
		src := strings.Repeat(opener, 100) + "*/"
		got, sum := commentsOf("a.js", src), 0
		for i, m := range got {
			sum += len(m.Text)
			if i < len(got)-1 && len(m.Keys) != 0 {
				t.Errorf("%q: comment %d runs into the next one and has keys %v", opener, i, m.Keys)
			}
		}
		if len(got) != 100 || sum > len(src) {
			t.Errorf("%q: %d comments, %d bytes of text of a file of %d", opener, len(got), sum, len(src))
		}
	}
}

// TestTheGuardedPluginAnswersCommentsAndReport: what main serves answers both, and the manifest names both and the
// files the reader reads.
func TestTheGuardedPluginAnswersCommentsAndReport(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Comments(wire.CommentsRequest{ToolVersion: "10.16.0"}); err != nil {
		t.Error(err)
	}
	if _, err := p.Report(wire.ReportRequest{ToolVersion: "10.16.0", Report: wire.File{Data: wire.Bytes{Data: []byte("[]")}}}); err != nil {
		t.Error(err)
	}
	data, err := os.ReadFile("5.2.2/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Provides []string
		Comments struct{ Files []string }
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	var files []string
	for _, ext := range commented {
		files = append(files, "**/*"+ext)
	}
	slices.Sort(files)
	slices.Sort(manifest.Comments.Files)
	if !slices.Contains(manifest.Provides, "report") || !slices.Contains(manifest.Provides, "comments") || !slices.Equal(manifest.Comments.Files, files) {
		t.Errorf("provides %q, comments in %q", manifest.Provides, manifest.Comments.Files)
	}
}

// TestADisableLooksAtNoMoreThanSoManyEnables: each disable looks at a bounded number of the enables behind it, so a
// file of many of both is not walked again for each comment. One further off ends nothing, and the range is longer.
func TestADisableLooksAtNoMoreThanSoManyEnables(t *testing.T) {
	for partial, line := range map[int]int{enableLimit - 1: enableLimit + 1, enableLimit: 2*enableLimit + 4} {
		src := "/* eslint-disable a, b */\n" + strings.Repeat("/* eslint-enable a */\n", partial) + "/* eslint-enable a, b */\n" + strings.Repeat("/* eslint-enable b */\n", partial+1) + "x\n"
		if got := commentsOf("a.js", src); len(got) != 1 || got[0].EndLine != line {
			t.Errorf("%d partial enables: ends on line %d, want %d", partial, got[0].EndLine, line)
		}
	}
}
