package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func spelling(language, options string, rules ...string) wire.BuildEntry {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "language", Target: "source", Severity: wire.SeverityError,
		Value: wire.Value(`"` + language + `"`), Rules: rules}}
	if options != "" {
		e.Options = wire.Value(options)
	}
	return e
}

func own(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

func built(t *testing.T, req wire.BuildRequest) wire.BuildResponse {
	t.Helper()
	out, err := Cspell{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func rootOf(e ...wire.BuildEntry) []wire.BuildPackage {
	return []wire.BuildPackage{{Entries: e}}
}

// TestBuildFileAndLine: the built file holds the root's language, and the line imports it from the folder of the
// config cspell reads, with ./ or ../ so that cspell does not take it for a package.
func TestBuildFileAndLine(t *testing.T) {
	out := built(t, wire.BuildRequest{Packages: rootOf(spelling("en-GB", "", "R1"))})
	if len(out.Files) != 2 || out.Files[0].Path != presetName || !strings.Contains(out.Files[0].Text, `"language": "en-GB"`) {
		t.Fatalf("files: %+v", out.Files)
	}
	want := wire.AddLine{File: "cspell.json", At: "/import", Form: wire.FormList, Target: "./" + builtPath}
	if len(out.Lines) != 1 || out.Lines[0] != want {
		t.Errorf("lines: %+v", out.Lines)
	}
	out = built(t, wire.BuildRequest{Packages: rootOf(spelling("en", "")), Own: []wire.File{own(".cspell.yaml", "words: [gragas]\n")}})
	if len(out.Lines) != 1 || out.Lines[0].File != ".cspell.yaml" {
		t.Errorf("lines with a config there: %+v", out.Lines)
	}
	if got := importOf("tools/spell/cspell.json"); got != "../../"+builtPath {
		t.Errorf("from two folders down: %s", got)
	}
}

// TestBuildNotDone: what one file cannot say for folders, levels and files is named, and a rule left out everywhere is
// not written.
func TestBuildNotDone(t *testing.T) {
	sub := wire.BuildPackage{Folder: "web", Entries: []wire.BuildEntry{spelling("de", "", "R2")}}
	out := built(t, wire.BuildRequest{Packages: append(rootOf(spelling("en", "", "R1")), sub),
		Level: []wire.RuleLevel{{Rule: "R1", Level: wire.SetWarn}}})
	var got []string
	for _, n := range out.NotDone {
		got = append(got, n.Rule+" "+n.What+" "+strings.Join(n.Folders, ","))
	}
	if want := []string{"R1 the warning level ", "R2 the entry web"}; !slices.Equal(got, want) {
		t.Errorf("not done: %q", got)
	}
	for _, req := range []wire.BuildRequest{
		{LeftOut: []wire.RuleLeftOut{{Rule: "R1"}}},
		{Level: []wire.RuleLevel{{Rule: "R1", Level: wire.SetReport}}},
	} {
		req.Packages = rootOf(spelling("en-GB", "", "R1"))
		out := built(t, req)
		if strings.Contains(out.Files[0].Text, "en-GB") {
			t.Errorf("a rule left out is written: %s", out.Files[0].Text)
		}
	}
}

// TestBuildRefusal: a refused entry is named where it stands in the request.
func TestBuildRefusal(t *testing.T) {
	bad := spelling("en", `{"reporters":[]}`, "R1")
	_, err := Cspell{}.Build(wire.BuildRequest{Packages: []wire.BuildPackage{{}, {Folder: "web", Entries: []wire.BuildEntry{bad}}}})
	refused, ok := err.(*wire.Error)
	if !ok || refused.Path != "/packages/1/entries/0/options" {
		t.Errorf("refusal: %v", err)
	}
}

// TestCompare: each setting of the project's config is ranked against the entry, on its own line.
func TestCompare(t *testing.T) {
	config := `{
  /* two
     lines */
  "import": ["./` + builtPath + `"],
  "words": ["gragas"],
  "ignorePaths": ["dist/**"],
  "minWordLength": 6,
  "flagWords": ["hte"],
  "language": "en"
}
`
	entry := spelling("en", "", "R1")
	text, err := sharedFile("", []wire.PresetEntry{entry.PresetEntry})
	if err != nil {
		t.Fatal(err)
	}
	out, err := Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(entry), Built: []wire.File{own(presetName, text)},
		Own: []wire.File{own("cspell.json", config)}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, l := range out.Lines {
		got = append(got, string(l.Theirs)+" "+string(l.Verdict)+" "+l.Rule+" "+strconv.Itoa(l.Line))
	}
	want := []string{
		`["hte"] stricter R1 8`, `["dist/**"] weaker R1 6`, `"en" covered R1 9`,
		`6 weaker R1 7`, `["gragas"] extra  5`,
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || len(out.Missing) != 0 || len(out.Unread) != 0 {
		t.Errorf("lines: %q, missing %v, unread %v", got, out.Missing, out.Unread)
	}
	out, err = Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(entry), Own: []wire.File{own("cspell.json", `{"language":"de"}`)}})
	if err != nil || len(out.Unread) != 0 || len(out.Missing) != 1 || len(out.Lines) != 1 || out.Lines[0].Verdict != wire.VerdictWeaker {
		t.Errorf("another language, no built file: %+v (%v)", out, err)
	}
}

// TestAVarietyOfTheLanguageHoldsIt: en, en-US and en-GB are one language, by the name's form.
func TestAVarietyOfTheLanguageHoldsIt(t *testing.T) {
	for _, c := range []struct {
		ours, theirs string
		want         wire.Verdict // "" for a setting that cannot be told
	}{
		{"en-GB", "en", wire.VerdictCovered},
		{"en-GB", "en-US", wire.VerdictCovered},
		{"en-GB", "EN_gb", wire.VerdictCovered},
		{"en-GB", "en,en-US en-GB", wire.VerdictCovered},
		{"en", "en-GB", wire.VerdictCovered},
		{"pt-BR", "pt_PT;pt", wire.VerdictCovered},
		{"sr-Latn-RS", "sr", wire.VerdictCovered},
		{"sr", "sr-Latn", wire.VerdictCovered},
		{"sr", "sr_Latn_RS", wire.VerdictCovered},
		{"fr", "french", ""},
		{"en-GB", "german", ""},
		{"ro", "romanian", ""},
		{"en-GB", "de", wire.VerdictWeaker},
		{"en-GB", "en,de-DE", wire.VerdictWeaker},
		{"en-GB", "en-GB|fr", wire.VerdictWeaker},
		{"en-GB", "", ""},
		{"en-GB", "english", ""},
		{"en-GB", "en,lorem-ipsum", ""},
		{"en-GB", "en-GB,*", wire.VerdictWeaker},
	} {
		entry := spelling(c.ours, "", "R1")
		theirs, err := json.Marshal(c.theirs)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Cspell{}.Compare(wire.CompareRequest{Packages: rootOf(entry),
			Own: []wire.File{own("cspell.json", `{"language":`+string(theirs)+`}`)}})
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" {
			if len(out.Lines) != 0 || len(out.Unread) != 1 {
				t.Errorf("%s against %q: %+v %+v, want it not told", c.ours, c.theirs, out.Lines, out.Unread)
			}
			continue
		}
		// The one line says which variety the project runs.
		if len(out.Unread) != 0 || len(out.Lines) != 1 || out.Lines[0].Verdict != c.want ||
			string(out.Lines[0].Ours) != `"`+c.ours+`"` || string(out.Lines[0].Theirs) != string(theirs) {
			t.Errorf("%s against %q: %+v %+v, want %s", c.ours, c.theirs, out.Lines, out.Unread, c.want)
		}
	}
}

// TestImportsBuilt: a config that imports the built file has it read before the run, and the entry is that of both.
func TestImportsBuilt(t *testing.T) {
	config := []wire.Config{{Path: "cspell.json", Data: &wire.Bytes{Data: []byte(`{"import":["./` + builtPath + `"]}`)}}}
	plan, err := Cspell{}.Plan(wire.PlanRequest{Target: "source", For: wire.ForConfig, Config: config})
	if err != nil || len(plan.Steps) != 2 || plan.Steps[0].Read == nil || plan.Steps[0].Read.Glob != builtPath {
		t.Fatalf("plan: %+v (%v)", plan, err)
	}
	exit := 0
	res, err := Cspell{}.Entries(wire.EntriesRequest{Target: "source", Config: config, Have: []wire.Result{
		{Kind: wire.KindRead, Files: []wire.File{own(builtPath, `{"language":"en-GB"}`)}},
		{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(`{"issues":[]}`)}, Stderr: &wire.Bytes{}},
	}})
	if err != nil || len(res.Entries) != 1 || string(res.Entries[0].Value) != `"en-GB"` {
		t.Errorf("entries: %+v (%v)", res, err)
	}
}
