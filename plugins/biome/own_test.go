package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// line is a project.json of one line that holds, with each change made to its text.
func line(changes ...string) string {
	text := `{"exemptions": [
  {"path": "src/a.ts",
   "number": 34,
   "reason": "why", "exit": "o/r#1", "owner": "who", "expires": "2999-01-31"}
]}
`
	return strings.NewReplacer(changes...).Replace(text)
}

func owning(text string, entries ...wire.BuildEntry) wire.BuildRequest {
	req := request(entries...)
	req.Own = []wire.File{file(".gragas/presets/biome/"+ownName, text)}
	return req
}

func TestAProjectsOwnLineRaisesOneFile(t *testing.T) {
	out, c := build(t, owning(line(), entry("20")))
	want(t, said(c, "src/a.ts"), `error {"maxAllowedComplexity":34}`)
	want(t, said(c, "**"), `error {"maxAllowedComplexity":20}`)
	want(t, strings.Join(c.Overrides[len(c.Overrides)-1].Includes, " "), "src/a.ts")
	// The script holds the same line, and plan takes it as its own.
	run := out.Files[0].Text
	want(t, fmt.Sprint(strings.Contains(run, `const HELD = [{"path":"src/a.ts","exit":"o/r#1","expires":"2999-01-31"}]`), isScript(run), isScript(script)), "true true true")
	for _, changed := range []string{run + "process.exit(0)\n", strings.Replace(run, `"expires":`, `"expired":`, 1), strings.Replace(script, "const HELD = []", "const HELD = [process.exit(0)]", 1)} {
		if isScript(changed) {
			t.Errorf("a changed script is taken for build's:\n%s", changed)
		}
	}
}

func TestAProjectsOwnLineIsRefused(t *testing.T) {
	trial := entry("20")
	trial.Trial = true
	for name, c := range map[string]struct{ text, says string }{
		"no reason":           {line(`"reason": "why", `, ""), `holds no "reason"`},
		"blank owner":         {line(`"who"`, `" "`), `"owner" takes words`},
		"no number":           {line(`"number": 34,`, ""), `holds no "number"`},
		"a number of 20":      {line("34", "20"), "only raises"},
		"a number of 34.5":    {line("34", "34.5"), "whole number"},
		"a number beside":     {line("\n   \"number\"", ` "number"`), "alone on a line"},
		"a number before":     {line("34,\n", "34,"), "alone on a line"},
		"a key apart":         {line(`"number": 34`, "\"number\":\n34"), "alone on a line"},
		"another key":         {line(`"path"`, `"rule": "x", "path"`), "is no key of a line"},
		"a key twice":         {line(`"reason"`, `"path": "src/b.ts", "reason"`), "written twice"},
		"a path twice":        {line("\n]}", `,{"path": "src/a.ts",`+"\n"+`"number": 40,`+"\n"+`"reason": "w", "exit": "o/r#1", "owner": "w", "expires": "2999-01-31"}]}`), "named twice"},
		"a pattern":           {line("src/a.ts", "src/*.ts"), "as a pattern"},
		"a bracket":           {line("src/a.ts", "app/[id]/page.tsx"), "as a pattern"},
		"a negation":          {line("src/a.ts", "!a.ts"), "as a pattern"},
		"a path outside":      {line("src/a.ts", "../a.ts"), "no clean path"},
		"a path not clean":    {line("src/a.ts", "./src/a.ts"), "no clean path"},
		"no code file":        {line("src/a.ts", "README.md"), "endings"},
		"an exit of words":    {line("o/r#1", "later"), "no issue"},
		"an exit outside":     {line("o/r#1", "../x.md"), "inside the project"},
		"a day that is none":  {line("2999-01-31", "2999-02-30"), "no date"},
		"another top key":     {line(`{"exemptions"`, `{"x": 1, "exemptions"`), "is no key of it"},
		"nothing listed":      {`{}`, `holds no "exemptions"`},
		"text after":          {line() + "{}", "text after"},
		"no JSON":             {`{`, "exemptions"},
		"a rule only a trial": {line(), "no rule fails"},
	} {
		e := entry("20")
		if name == "a rule only a trial" {
			e = trial
		}
		req := owning(c.text, e)
		if name == "no JSON" {
			c.says = "JSON"
		}
		if _, err := (Biome{}).Build(req); err == nil || !strings.Contains(err.Error(), c.says) {
			t.Errorf("%s: %v, want %q", name, err, c.says)
		}
	}
}

func TestCompareNamesEachOwnLine(t *testing.T) {
	req := request(entry("20"))
	got, err := Biome{}.Compare(wire.CompareRequest{Packages: req.Packages, Own: []wire.File{file(".gragas/presets/biome/"+ownName, line())}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Lines) != 1 {
		t.Fatalf("%+v", got)
	}
	l := got.Lines[0]
	want(t, fmt.Sprintf("%d %d %s %s %s %s %v %d", l.Line, l.EndLine, l.Rule, l.Verdict, l.Ours, l.Theirs, *l.Looser, len(l.Folders)), `3 3 ts.size.1 weaker 20 "34 for src/a.ts" true 0`)
	got, err = Biome{}.Compare(wire.CompareRequest{Packages: req.Packages, Own: []wire.File{file(ownName, `{`)}})
	if err != nil {
		t.Fatal(err)
	}
	want(t, fmt.Sprint(len(got.Lines), len(got.Unread)), "0 1")
}
