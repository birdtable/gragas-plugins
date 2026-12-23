package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// commentAnswers is what a plan of the text and a merge of it as the preset answer.
func commentAnswers(t *testing.T, p plugin.Plugin, text string) (planned, merged error) {
	t.Helper()
	_, planned = p.Plan(wire.PlanRequest{
		Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{{Path: "rules.yml", Data: &wire.Bytes{Data: []byte(text)}}}},
		For:      "config", Target: "source",
	})
	_, merged = merger{}.Merge(wire.MergeRequest{Preset: []wire.File{file("rules.yml", text)}})
	return planned, merged
}

// TestACommentEndsWhereItsLineDoes: a comment line that holds a line end of YAML's own is refused by plan and merge,
// wherever it stands, and no other line is.
func TestACommentEndsWhereItsLineDoes(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	type refused struct {
		text string
		line string
	}
	cases := map[string]refused{}
	for form, f := range map[string]struct{ first, second, between, after string }{
		"JSON":  {`{"id":"a","language":"JavaScript","rule":{"pattern":"a"}}`, `{"id":"b","language":"JavaScript","rule":{"pattern":"b"}}`, "2", "3"},
		"block": {"id: a\nlanguage: JavaScript\nrule:\n  pattern: a", "id: b\nlanguage: JavaScript\nrule:\n  pattern: b", "5", "6"},
	} {
		for name, end := range map[string]string{"CR": "\r", "U+0085": "\u0085", "U+2028": "\u2028", "U+2029": "\u2029"} {
			cases[form+", "+name+" in the first line"] = refused{"# x" + end + "# y\n" + f.first + "\n", "1"}
			cases[form+", "+name+" before the # between two rules"] = refused{f.first + "\n" + end + "# y\n---\n" + f.second + "\n", f.between}
		}
		cases[form+", a second opening line"] = refused{"# x\n# y\u2028# z\n" + f.first + "\n", "2"}
		cases[form+", between two rules"] = refused{f.first + "\n# y\u2028# z\n---\n" + f.second + "\n", f.between}
		cases[form+", an indented comment"] = refused{f.first + "\n  # y\u2028# z\n---\n" + f.second + "\n", f.between}
		cases[form+", a whole document in comment lines"] = refused{f.first + "\n---\n# y\u2028" + f.second + "\n---\n" + f.second + "\n", f.after}
	}
	const a, b = `{"id":"a","language":"JavaScript","rule":{"pattern":"a"}}`, `{"id":"b","language":"JavaScript","rule":{"pattern":"b"}}`
	for name, end := range map[string]string{"CR": "\r", "U+0085": "\u0085", "U+2028": "\u2028", "U+2029": "\u2029"} {
		cases["a marker's comment, "+name] = refused{"--- # x" + end + a + "\n---\n" + b + "\n", "1"}
	}
	cases["a marker's comment after a tab"] = refused{"---\t# x\u2028" + a + "\n---\n" + b + "\n", "1"}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			want := "rules.yml line " + c.line + " is a comment that holds another line end: a comment ends where its line does"
			planned, merged := commentAnswers(t, p, c.text)
			for _, got := range []struct {
				op, at string
				err    error
			}{{"plan", "/config/0/data/text", planned}, {"merge", "/preset/0", merged}} {
				if got.err == nil || refusedAt(got.err) != got.at || !strings.Contains(got.err.Error(), want) {
					t.Errorf("%s: got %v, want a refusal at %s: %s", got.op, got.err, got.at, want)
				}
			}
		})
	}
	const rule = `{"id":"a","language":"JavaScript","rule":{"pattern":"a"}}` + "\n"
	for name, text := range map[string]string{
		"a plain opening line":        "# gragas:preset\n" + rule,
		"CRLF":                        "# gragas:preset\r\nid: a\r\nlanguage: JavaScript\r\nrule:\r\n  pattern: a\r\n",
		"a tab":                       "#\tgragas:preset\n" + rule,
		"a marker with a comment":     rule + "--- # plain\n" + `{"id":"b","language":"JavaScript","rule":{"pattern":"b"}}` + "\n",
		"a marker's comment and CRLF": "id: a\r\nlanguage: JavaScript\r\nrule:\r\n  pattern: a\r\n--- # plain\r\nid: b\r\nlanguage: JavaScript\r\nrule:\r\n  pattern: b\r\n",
		"letters outside ASCII":       "# é ß 名\n" + rule,
		"a # inside a JSON string":    `{"id":"a","language":"JavaScript","message":"# x","rule":{"pattern":"a"}}` + "\n",
		"U+2028 inside a JSON string": "{\"id\":\"a\",\"language\":\"JavaScript\",\"message\":\"x\u2028y\",\"rule\":{\"pattern\":\"a\"}}\n",
	} {
		t.Run(name, func(t *testing.T) {
			if planned, merged := commentAnswers(t, p, text); planned != nil || merged != nil {
				t.Errorf("plan %v, merge %v, want both taken", planned, merged)
			}
		})
	}
}

// TestTwoRulesPartedByAnotherLineEndAreRefused: where a marker stands between line ends other than LF, the entries
// refuse the text.
func TestTwoRulesPartedByAnotherLineEndAreRefused(t *testing.T) {
	for name, end := range map[string]string{"CR": "\r", "U+2028": "\u2028"} {
		t.Run(name, func(t *testing.T) {
			text := `{"id":"a","language":"JavaScript","rule":{"pattern":"a"}}` + end + "---" + end +
				`{"id":"b","language":"JavaScript","rule":{"pattern":"b"}}` + "\n"
			request, err := json.Marshal(map[string]any{"contract": 3, "features": []string{}, "op": "entries", "body": map[string]any{
				"target": "source", "tool_version": "0.51.0", "have": []any{},
				"config": []any{map[string]any{"path": "rules.yml", "data": map[string]string{"text": text}}},
			}})
			if err != nil {
				t.Fatal(err)
			}
			got := string(answer(t, request))
			if !strings.Contains(got, "expected a single document") {
				t.Errorf("not refused as two documents: %s", got)
			}
		})
	}
}
