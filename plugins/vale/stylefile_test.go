package main

import (
	"encoding/json"
	"path"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// ruled is an error entry that carries its Vale rule in its options.
func ruled(key, options string) wire.BuildEntry {
	e := built(key, wire.SeverityError, "docs.voice.1")
	e.Options = wire.Value(options)
	return e
}

func one(entries ...wire.BuildEntry) wire.BuildRequest {
	return wire.BuildRequest{Mark: "Made by a test.", Packages: []wire.BuildPackage{{Entries: entries}}}
}

func paths(files []wire.BuiltFile) string {
	var out []string
	for _, f := range files {
		out = append(out, f.Path)
	}
	return strings.Join(out, " ")
}

const emDash = `{"message":"Use a comma or a full stop, not an em dash.","extends":"existence","level":"error","tokens":["—"],"nonword":true,"link":"https://example.com/a?b=1&c=<d>"}`

// TestBuildWritesTheRuleOfAnEntry. Risk: a rule the rulebook binds has no style file, so Vale fails the run or a
// project writes the rule by hand.
func TestBuildWritesTheRuleOfAnEntry(t *testing.T) {
	got, err := Vale{}.Build(one(ruled("House.EmDash", emDash)))
	if err != nil {
		t.Fatal(err)
	}
	const want = "# Made by a test.\n" + `{
  "extends": "existence",
  "level": "error",
  "link": "https://example.com/a?b=1&c=<d>",
  "message": "Use a comma or a full stop, not an em dash.",
  "nonword": true,
  "tokens": [
    "—"
  ]
}
`
	if p := paths(got.Files); p != "shared.vale.ini styles/House/EmDash.yml" {
		t.Fatalf("built %s", p)
	}
	if f := got.Files[1]; f.Text != want || f.Role != wire.RoleBuilt {
		t.Errorf("%s (%s) is %q, not %q", f.Path, f.Role, f.Text, want)
	}
	var m struct {
		Build struct {
			Names []string `json:"names"`
		} `json:"build"`
	}
	if err := json.Unmarshal(read(t, bundle, "plugin.json"), &m); err != nil {
		t.Fatal(err)
	}
	named := false
	for _, n := range m.Build.Names {
		ok, err := path.Match(n, got.Files[1].Path)
		named = named || ok && err == nil
	}
	if !named {
		t.Errorf("build.names %v does not match %s, so gragas refuses the answer", m.Build.Names, got.Files[1].Path)
	}
}

// TestBuildWritesARuleFileWhereItsRuleRuns. Risk: a rule that is on has no file, or the project's own line turns on a
// rule whose file was not written.
func TestBuildWritesARuleFileWhereItsRuleRuns(t *testing.T) {
	off := ruled("House.EmDash", emDash)
	off.Off, off.Severity = true, ""
	req := one(off)
	for _, c := range []struct {
		name, own, want string
	}{
		{"off", "", "shared.vale.ini"},
		{"off, and on by the project's line", "[*.md]\nHouse.EmDash = error\n", "shared.vale.ini styles/House/EmDash.yml"},
	} {
		req.Own = []wire.File{}
		if c.own != "" {
			req.Own = []wire.File{{Path: ".gragas/presets/vale/" + ownName, Data: wire.Bytes{Data: []byte(c.own)}}}
		}
		got, err := Vale{}.Build(req)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if p := paths(got.Files); p != c.want {
			t.Errorf("%s: built %s, not %s", c.name, p, c.want)
		}
	}
	// Left out everywhere: no line, and no file.
	req = one(ruled("House.EmDash", emDash))
	req.LeftOut = []wire.RuleLeftOut{{Rule: "docs.voice.1", Until: "2027-02-01"}}
	got, err := Vale{}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	if p := paths(got.Files); p != "shared.vale.ini" {
		t.Errorf("left out: built %s", p)
	}
}

// TestBuildRefusesARuleThatIsNotData. Risk: a built style file runs a program, reads a file from outside its style or
// takes another rule's definition, or is written where Vale's own files are.
func TestBuildRefusesARuleThatIsNotData(t *testing.T) {
	rule := func(members string) string { return `{"message":"m","level":"error",` + members + `}` }
	exist := rule(`"extends":"existence","tokens":["x"]`)
	for _, c := range []struct {
		name, key, options, why string
	}{
		{"a program", "House.A", rule(`"extends":"script","script":"a.tengo"`), "script"},
		{"word lists by path", "House.A", rule(`"extends":"spelling","dictionaries":["en_US"]`), "spelling"},
		{"a formula", "House.A", rule(`"extends":"metric","formula":"1","condition":"> 0"`), "metric"},
		{"another rule's", "House.A", rule(`"extends":"Other.Rule"`), "Other.Rule"},
		{"an action", "House.A", rule(`"extends":"existence","tokens":["x"],"action":{"name":"suggest","params":["a.tengo"]}`), "action"},
		{"an affix file", "House.A", rule(`"extends":"existence","tokens":["x/S"],"affix":"../x.aff"`), "affix"},
		{"a model file", "House.A", rule(`"extends":"sequence","tokens":[{"pattern":"x"}],"model":"../x"`), "model"},
		{"a key of no kind", "House.A", rule(`"extends":"existence","tokens":["x"],"swap":{"a":"b"}`), "swap"},
		{"a key in capitals", "House.A", rule(`"extends":"existence","tokens":["x"],"Action":{}`), "Action"},
		{"no extends", "House.A", `{"message":"m"}`, "extends"},
		{"no message", "House.A", `{"extends":"existence","tokens":["x"]}`, "message"},
		{"a level of no kind", "House.A", `{"message":"m","extends":"existence","tokens":["x"],"level":"fatal"}`, "level"},
		{"no value", "House.A", rule(`"extends":"existence","tokens":null`), "tokens"},
		{"no object", "House.A", `["existence"]`, "object"},
		{"Vale's own style", "Vale.Repetition", exist, "Vale"},
		{"Vale's own style in another case", "VALE.Mine", exist, "Vale"},
		{"Vale's vocabularies", "Config.A", exist, "Config"},
		{"a path for a style", "../x.A", exist, "Style.Rule"},
		{"a path for a rule", "House.a/b", exist, "Style.Rule"},
	} {
		_, err := Vale{}.Build(one(ruled(c.key, c.options)))
		if err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: %s with %s is answered %v, want a refusal that names %q", c.name, c.key, c.options, err, c.why)
		}
	}
}

// TestBuildRefusesTwoRulesForOneFile. Risk: one package's definition silently stands for another's.
func TestBuildRefusesTwoRulesForOneFile(t *testing.T) {
	other := strings.Replace(emDash, "—", "--", 1)
	two := func(a, b wire.BuildEntry) wire.BuildRequest {
		return wire.BuildRequest{Packages: []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{a}}, {Folder: "docs", Entries: []wire.BuildEntry{b}}}}
	}
	for _, c := range []struct {
		name string
		req  wire.BuildRequest
		why  string
	}{
		{"two definitions", two(ruled("House.A", emDash), ruled("House.A", other)), "differ"},
		{"two styles of one folder", two(ruled("House.A", emDash), ruled("house.B", emDash)), "case"},
		{"two rules of one file", two(ruled("House.Dash", emDash), ruled("House.dash", emDash)), "case"},
	} {
		if _, err := (Vale{}).Build(c.req); err == nil || !strings.Contains(err.Error(), c.why) {
			t.Errorf("%s: answered %v, want a refusal that names %q", c.name, err, c.why)
		}
	}
	// The same rule twice, its members in another order, is one file.
	again := `{"extends":"existence","message":"Use a comma or a full stop, not an em dash.","level":"error","tokens":["—"],"nonword":true,"link":"https://example.com/a?b=1&c=<d>"}`
	got, err := Vale{}.Build(two(ruled("House.A", emDash), ruled("House.A", again)))
	if err != nil {
		t.Fatal(err)
	}
	if p := paths(got.Files); p != "shared.vale.ini styles/House/A.yml" {
		t.Errorf("built %s", p)
	}
}

// TestBuildWritesARuleYAMLReadsBack. Risk: a character JSON leaves as it is means something else to YAML, so Vale
// looks for another text and nothing says so.
func TestBuildWritesARuleYAMLReadsBack(t *testing.T) {
	for _, r := range []rune{0x7f, 0x80, 0x85, 0x9f, 0x2028, 0x2029, 0xfffe, 0xffff} {
		token := "a" + string(r) + "b"
		o, err := json.Marshal(map[string]any{"extends": "existence", "message": token, "tokens": []string{token}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := Vale{}.Build(one(ruled("House.A", string(o))))
		if err != nil {
			t.Fatalf("U+%04X: %v", r, err)
		}
		var read struct {
			Message string   `yaml:"message"`
			Tokens  []string `yaml:"tokens"`
		}
		if err := yaml.Unmarshal([]byte(got.Files[1].Text), &read); err != nil {
			t.Errorf("U+%04X: the rule file does not parse: %v", r, err)
		} else if read.Message != token || len(read.Tokens) != 1 || read.Tokens[0] != token {
			t.Errorf("U+%04X: read back as %+q and %+q, not %+q", r, read.Message, read.Tokens, token)
		}
	}
}

// TestBuildRefusesAMarkThatEndsItsLine. Risk: the mark ends its comment line, and what follows is read as the file.
func TestBuildRefusesAMarkThatEndsItsLine(t *testing.T) {
	for _, r := range []rune{0x7f, 0x80, 0x85, 0x9f, 0x2028} {
		req := one(ruled("House.A", emDash))
		req.Mark = "Made" + string(r) + "by a test."
		if _, err := (Vale{}).Build(req); err == nil || !strings.Contains(err.Error(), "control character") {
			t.Errorf("U+%04X in the mark is answered %v, want a refusal", r, err)
		}
	}
}
