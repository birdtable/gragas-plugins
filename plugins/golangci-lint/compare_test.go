package main

import (
	"encoding/json"
	"go.yaml.in/yaml/v3"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// asGragasGives is the path gragas gives compare the built file at.
const asGragasGives = ".gragas/presets/golangci-lint/" + mergeFile

// TestCompareNeverHoldsALooserLine: each of these lines of a project's own file takes something from the entries, or
// may. Built with the line in it, compare answers it as weaker, lists it as unread, or names a rule as missing; or
// build refuses the line.
func TestCompareNeverHoldsALooserLine(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	var entries []wire.BuildEntry
	for key, options := range map[string]string{
		"depguard":    `{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"use io"}]}}}`,
		"errcheck":    `{"check-blank":true}`,
		"forbidigo":   `{"forbid":[{"pattern":"^print$","msg":"no"}]}`,
		"govet":       "",
		"revive":      `{"rules":[{"name":"exported"}]}`,
		"staticcheck": "",
	} {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: "error", Rules: []string{key}}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		entries = append(entries, e)
	}
	packages := []wire.BuildPackage{{Entries: entries}}
	for _, own := range []string{
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"text":"x"}]}}}`,
		`{"Linters":{"Exclusions":{"Rules":[{"Linters":["ErrCheck"],"source":"x"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"text":"x"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path-except":"^a/"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["errcheck"],"path":".*"}]}}}`,
		`{"linters":{"exclusions":{"rules":[{"linters":["gosimple"]}]}}}`,
		`{"linters":{"exclusions":{"paths":["."]}}}`,
		`{"linters":{"exclusions":{"paths-except":["^a/"]}}}`,
		`{"linters":{"exclusions":{"presets":["std-error-handling"]}}}`,
		`{"linters":{"exclusions":{"rules":{"path":"^a/"}}}}`,
		`{"linters.exclusions.rules":[{"linters":["errcheck"]}]}`,
		`{"linters":{"exclusions":{"generated":"lax"}}}`,
		`{"Linters.Exclusions.Generated":"strict"}`,
		`{"linters":{"settings":{"errcheck":{"check-blank":false}}}}`,
		`{"linters":{"settings":{"depguard":null}}}`,
		`{"linters":{"settings":null}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"files":["!$all"]}}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main.files":["!$all"]}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"allow":["io/ioutil"]}}}}}}`,
		`{"linters":{"settings":{"depguard":{"rules":{"Main.Allow":["io/ioutil"]}}}}}`,
		`{"Linters.Settings.depguard.rules.MAIN.list-mode":"lax"}`,
		`{"linters":{"settings":{"depguard":{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"fine"}]}}}}}}`,
		`{"linters":{"settings":{"forbidigo":{"forbid":[{"pattern":"^print$","msg":"x"}]}}}}`,
		`{"linters":{"settings":{"forbidigo":{"forbid":[{"Pattern":"^print$","msg":"x"}]}}}}`,
		`{"linters":{"settings":{"revive":{"rules":[{"name":"exported","disabled":true}]}}}}`,
		`{"linters":{"settings":{"revive":{"rules":[{"Name":"exported","Disabled":true}]}}}}`,
		`{"linters":{"settings":{"govet":{"disable":["printf"]}}}}`,
		`{"linters":{"disable":["errcheck"]}}`,
		`{"Linters":{"Disable":["ErrCheck"]}}`,
		`{"linters.disable":["errcheck"]}`,
		`{"linters":{"disable":"errcheck"}}`,
		`{"Linters.Disable":"govet,errcheck"}`,
		`{"linters":{"disable":["govet"]}}`,
		`{"linters":{"disable":["Stylecheck"]}}`,
		`{"linters":{"fast-only":true}}`,
		`{"linters":{"Fast-Only":"true"}}`,
		`{"linters":{"default":"none"}}`,
		`{"Linters.Default":"Fast"}`,
		`{"linters":{"enable":null}}`,
		`{"linters":{"enable":"gocritic"}}`,
		`{"severity":{"rules":[{"linters":["errcheck"],"severity":"info"}]}}`,
		`{"severity":{"default":"info"}}`,
		`{"issues":{"new":true}}`,
		`{"issues":{"new-from-rev":"HEAD~1"}}`,
		`{"issues.new-from-merge-base":"main"}`,
		`{"Issues":{"New-From-Patch":"p.diff"}}`,
		`{"run":{"tests":false}}`,
		`{"run.tests":"false"}`,
		`{"issues":{"max-issues-per-linter":1}}`,
		`{"issues.max-same-issues":1}`,
		`{"Issues":{"Uniq-By-Line":true}}`,
		`{"issues":{"uniq-by-line":null}}`,
		"run:\n  build-tags: &t [a]\nissues:\n  other: *t\n",
	} {
		file := []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(own)}}}
		built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Packages: packages, Own: file,
			Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}})
		if err != nil {
			continue
		}
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Own: file,
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}})
		if err != nil {
			t.Errorf("%s: %v", own, err)
			continue
		}
		held := len(got.Unread) == 0 && len(got.Missing) == 0
		var said []wire.Verdict
		for _, l := range got.Lines {
			said = append(said, l.Verdict)
			held = held && l.Verdict != wire.VerdictWeaker
		}
		if held {
			t.Errorf("%s: compare = %q, nothing weaker and nothing unread", own, said)
		}
	}
}

// TestADepguardRuleOfTheProjectsOwnOnlyForbidsMore: depguard asks every rule that matches a file, so a rule under a
// name the rulebook does not have forbids more, its files and allow too. The same lines under the rulebook's name, or a
// new name in the place of the rulebook's rule, take something from it.
func TestADepguardRuleOfTheProjectsOwnOnlyForbidsMore(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const rulebooks = `{"rules":{"main":{"deny":[{"pkg":"io/ioutil","desc":"use io"}]}}}`
	const theirs = `{"files":["**/api/*.go"],"allow":["$gostd"],"list-mode":"strict","deny":[{"pkg":"os","desc":"no"}]}`
	compared := func(options, own string) wire.CompareResponse {
		t.Helper()
		entry := wire.PresetEntry{Key: "depguard", Target: "source", Severity: "error", Rules: []string{"depguard"},
			Options: wire.Value(options)}
		packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: entry}}}}
		file := []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(own)}}}
		built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Packages: packages, Own: file,
			Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Own: file,
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	rule := func(name string) string {
		return `{"linters":{"settings":{"depguard":{"rules":{"` + name + `":` + theirs + `}}}}}`
	}

	got := compared(rulebooks, rule("api"))
	if len(got.Unread) != 0 || len(got.Missing) != 0 || len(got.Lines) != 4 {
		t.Errorf("a rule of its own: lines = %v, unread = %v, missing = %v", got.Lines, got.Unread, got.Missing)
	}
	for _, l := range got.Lines {
		if l.Verdict != wire.VerdictExtra {
			t.Errorf("a rule of its own: line %d is %q", l.Line, l.Verdict)
		}
	}
	if got := compared(rulebooks, rule("main")); len(got.Unread) == 0 {
		t.Errorf("the rulebook's name: lines = %v, nothing unread", got.Lines)
	}
	// A built file without the rulebook's rule, the project's own in its place. Build refuses a null over that rule.
	gone, err := p.Compare(wire.CompareRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
			Key: "depguard", Target: "source", Severity: "error", Rules: []string{"depguard"}, Options: wire.Value(rulebooks)}}}}},
		Own: []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(rule("api"))}}},
		Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(
			`{"linters":{"enable":["depguard"],"settings":{"depguard":{"rules":{"api":` + theirs + `}}}}}`)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(gone.Missing) == 0 {
		t.Errorf("the rulebook's rule gone: lines = %v, nothing missing", gone.Lines)
	}
	// settings.yml's rules stand beside the entries' in the built file, and no request holds them.
	const settings = `{"linters":{"settings":{"depguard":{"rules":{"cli-flags":{"deny":[{"pkg":"flag","desc":"use cli"}]}}}}}}`
	for name, own := range map[string]string{"settings.yml's name": rule("cli-flags"), "a new name beside it": rule("api")} {
		packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
			Key: "depguard", Target: "source", Severity: "error", Rules: []string{"depguard"}, Options: wire.Value(rulebooks)}}}}}
		file := []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(own)}}}
		built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Packages: packages, Own: file,
			Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte(settings)}}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Own: file,
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Unread) != 3 {
			t.Errorf("%s: lines = %v, unread = %v", name, got.Lines, got.Unread)
		}
	}
	// Where the entry gives no rule, the list comes from settings.yml, and whether a rule takes from it is not known.
	bare, err := p.Compare(wire.CompareRequest{
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
			Key: "depguard", Target: "source", Severity: "error", Rules: []string{"depguard"}}}}}},
		Own:   []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(rule("api"))}}},
		Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(`{"linters":{"enable":["depguard"]}}`)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	// files, allow and list-mode are not judged; the deny row forbids more whatever the list.
	if len(bare.Unread) != 3 || len(bare.Lines) != 1 || bare.Lines[0].Verdict != wire.VerdictExtra {
		t.Errorf("no rule of the rulebook's: lines = %v, unread = %v", bare.Lines, bare.Unread)
	}
}

// TestCompareGivesTheWholeOptionsWhereANumberDiffers: gragas keeps a value in place of the linter's whole options, so a
// line of one number has both objects, with all the project set beside it. Risk: a project is never offered to keep its
// number, or keeps it and loses the rulebook's other settings or its own.
func TestCompareGivesTheWholeOptionsWhereANumberDiffers(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const rulebooks = `{"lines":60,"statements":40}`
	entry := wire.PresetEntry{Key: "funlen", Target: "source", Severity: "error", Rules: []string{"funlen"}, Options: wire.Value(rulebooks)}
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: entry}}}}
	for _, c := range []struct {
		name, own string
		want      []string
	}{
		{"one number", `{"linters":{"settings":{"funlen":{"lines":500}}}}`,
			[]string{`weaker {"lines":60,"statements":40} {"lines":500,"statements":40}`}},
		{"two looser ones and one beside", `{"linters":{"settings":{"funlen":{"lines":500,"statements":90,"ignore-comments":true}}}}`,
			[]string{
				`weaker {"lines":60,"statements":40} {"ignore-comments":true,"lines":500,"statements":90}`,
				`weaker {"lines":60,"statements":40} {"ignore-comments":true,"lines":500,"statements":90}`,
			}},
		// the object would hold a string where the entry has a number
		{"beside a number written as a string", `{"linters":{"settings":{"funlen":{"lines":"500","statements":90}}}}`, []string{`weaker "40" "90"`}},
		// funlen reads a number below 0 as no check at all
		{"a check switched off", `{"linters":{"settings":{"funlen":{"lines":-1}}}}`, []string{`weaker "60" "-1"`}},
		{"a check switched off beside a looser one", `{"linters":{"settings":{"funlen":{"lines":500,"statements":-1}}}}`,
			[]string{`weaker "40" "-1"`, `weaker "60" "500"`}},
	} {
		file := []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(c.own)}}}
		built, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Packages: packages, Own: file,
			Inputs: []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}}})
		if err != nil {
			t.Fatal(err)
		}
		got, err := p.Compare(wire.CompareRequest{Packages: packages, Own: file,
			Built: []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(built.Files[0].Text)}}}})
		if err != nil {
			t.Fatal(err)
		}
		var sides []string
		for _, l := range got.Lines {
			ours := string(l.Ours)
			if ours == "" {
				ours = `""`
			}
			sides = append(sides, string(l.Verdict)+" "+ours+" "+string(l.Theirs))
		}
		slices.Sort(sides)
		slices.Sort(c.want)
		if !slices.Equal(sides, c.want) {
			t.Errorf("%s:\ngot  %q\nwant %q\nunread %v", c.name, sides, c.want, got.Unread)
		}
	}
}

// TestStricterKnowsWhatSwitchesACheckOff: some numbers switch a check off or stand for the tool's default. Risk: a
// project's line that switches a check off reads as stricter than the rulebook's limit.
func TestStricterKnowsWhatSwitchesACheckOff(t *testing.T) {
	for _, c := range []struct {
		setting string
		a, b    int
		side    int
		known   bool
	}{
		{"funlen.lines", -1, 60, 1, true},
		{"funlen.statements", 40, -1, -1, true},
		{"funlen.statements", -1, 0, 1, true},
		{"funlen.lines", -1, -2, 0, true},
		{"funlen.lines", 0, 60, 0, false},
		{"funlen.lines", 0, 0, 0, true},
		{"cyclop.package-average", 0, 5, 1, true},
		{"cyclop.package-average", 5, -1, -1, true},
		{"cyclop.max-complexity", 0, 10, 0, false},
		{"gocyclo.min-complexity", 10, 20, -1, true},
	} {
		if side, known := stricter(c.setting, c.a, c.b); side != c.side || known != c.known {
			t.Errorf("%s %d against %d: got %d %v, want %d %v", c.setting, c.a, c.b, side, known, c.side, c.known)
		}
	}
}

// TestACheckIsSwitchedOffOnlyWhereItWasOn: an entry that names no number has the tool's default, which has some checks
// on and others off. Risk: a kept object switches such a check off, or none is offered over a check that never ran.
func TestACheckIsSwitchedOffOnlyWhereItWasOn(t *testing.T) {
	node := func(text string) *yaml.Node {
		var doc yaml.Node
		if err := yaml.Unmarshal([]byte(text), &doc); err != nil {
			t.Fatal(err)
		}
		return doc.Content[0]
	}
	for _, c := range []struct {
		linter, had, held string
		want              bool
	}{
		{"funlen", `{"lines":60}`, `{"lines":60,"statements":-1}`, true},
		{"funlen", `{"statements":-1}`, `{"statements":-1}`, false},
		{"cyclop", `{"max-complexity":10}`, `{"max-complexity":10,"package-average":0}`, false},
		{"cyclop", `{"package-average":5}`, `{"package-average":0}`, true},
	} {
		if got := switchesACheckOff(c.linter, node(c.had), node(c.held)); got != c.want {
			t.Errorf("%s %s to %s: got %v, want %v", c.linter, c.had, c.held, got, c.want)
		}
	}
}

// TestAWeakerLineOfNoRuleNamesItsSetting: gragas knows a recorded line of no rule by tool, file, text and value.
// Risk: a record made for one setting excuses the same text under another one.
func TestAWeakerLineOfNoRuleNamesItsSetting(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	const row = `{"linters":["errcheck"],"path":"^a/","severity":"info"}`
	for _, c := range []struct{ name, key, own, rule, want string }{
		{"paths", "errcheck", `{"linters":{"exclusions":{"paths":["internal/old/"]}}}`, "", `linters.exclusions.paths: internal/old/`},
		{"paths-except", "errcheck", `{"linters":{"exclusions":{"paths-except":["internal/old/"]}}}`, "", `linters.exclusions.paths-except: internal/old/`},
		{"a formatter's paths", "gofumpt", `{"formatters":{"exclusions":{"paths":["internal/old/"]}}}`, "", `formatters.exclusions.paths: internal/old/`},
		{"generated", "errcheck", `{"linters":{"exclusions":{"generated":"lax"}}}`, "", `linters.exclusions.generated: lax`},
		{"a formatter's generated", "gofumpt", `{"formatters":{"exclusions":{"generated":"lax"}}}`, "", `formatters.exclusions.generated: lax`},
		{"other letters, one dotted key", "errcheck", `{"Linters.Exclusions.Paths-Except":["internal/old/"]}`, "", `linters.exclusions.paths-except: internal/old/`},
		{"a number", "errcheck", `{"issues":{"max-same-issues":3}}`, "", `issues.max-same-issues: 3`},
		{"a row that names no linter", "errcheck", `{"linters":{"exclusions":{"rules":[{"text":"x"}]}}}`, "", `linters.exclusions.rules: {"text":"x"}`},
		{"a severity row that names no linter", "errcheck", `{"severity":{"rules":[{"text":"x"}]}}`, "", `severity.rules: {"text":"x"}`},
		{"an exclusion row of a rule", "errcheck", `{"linters":{"exclusions":{"rules":[` + row + `]}}}`, "errcheck", row},
		{"a severity row of a rule", "errcheck", `{"severity":{"rules":[` + row + `]}}`, "errcheck", `severity.rules: ` + row},
		{"a linter switched off keeps its value", "errcheck", `{"linters":{"disable":["errcheck"]}}`, "errcheck", `off`},
		// The entry's key is not written as the row writes the linter, so no rule is bound to the name.
		{"a named linter of no rule", "Errcheck", `{"linters":{"disable":["errcheck"]}}`, "", `linters.disable: off`},
	} {
		entry := wire.PresetEntry{Key: c.key, Target: "source", Severity: "error", Rules: []string{strings.ToLower(c.key)}}
		got, err := p.Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: entry}}}},
			Own:      []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(c.own)}}},
			Built:    []wire.File{{Path: asGragasGives, Data: wire.Bytes{Data: []byte(`{}`)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var weaker []string
		for _, l := range got.Lines {
			if l.Verdict == wire.VerdictWeaker {
				var said string
				if err := json.Unmarshal(l.Theirs, &said); err != nil {
					t.Fatal(err)
				}
				weaker = append(weaker, l.Rule+" | "+said)
			}
		}
		if want := []string{c.rule + " | " + c.want}; !slices.Equal(weaker, want) {
			t.Errorf("%s: weaker = %q, want %q, unread %v", c.name, weaker, want, got.Unread)
		}
	}
}
