package main

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// answered is the plugin's answer to the case of that name.
func answered(t *testing.T, name string) string {
	t.Helper()
	for _, k := range cases() {
		if k.name == name {
			return strings.TrimSpace(string(answer(t, envelope(t, k))))
		}
	}
	t.Fatalf("no case %s", name)
	return ""
}

// TestAnswers holds the answer of each case by what it must say.
func TestAnswers(t *testing.T) {
	for name, want := range map[string][]string{
		"1-plan":      {`"--config","{scratch}/gragas-htmlvalidate.json","--print-config","{scratch}/gragas-probe.html"`, `{\"extends\":[\"./.htmlvalidate.json\"],\"root\":true}`, `"level":"isolated"`},
		"2-plan":      {`"--config","{scratch}/gragas-htmlvalidate.json","--print-config","{scratch}/gragas-probe.html"`, `"final":false`},
		"8-plan":      {`"--config","{scratch}/gragas-printed.json","--dump-tokens","{scratch}/a.html"`, `"--config","{scratch}/gragas-printed.json","--formatter","json","{scratch}/a.html"`, `"final":true`},
		"3-plan":      {`"--config","{scratch}/gragas-htmlvalidate.json"`, `{\"extends\":[\"html-validate:recommended\"],\"root\":true}`},
		"11-entries":  {`"key":"no-inline-style","on":true,"severity":"error"`, `"severity":"warning","options":{"relaxed":true}`, `"key":"void-style","on":false`},
		"12-entries":  {`did not print the config: exit 1: bad config`},
		"21-findings": {`"ran":true`, `"key":"no-inline-style"`, `"path":"a.html"`},
		"22-findings": {`"ran":true,"findings":[]`},
		"23-findings": {`"ran":false`, `bad config`},
		"9-plan":      {`{\"extends\":[\"./gragas-print.mjs\"],\"root\":true}`, `"path":"gragas-print.mjs"`, `"final":false`},
		"24-findings": {`"ran":true`, `"key":"html-validate-disable"`, `"line":1,"column":1,"severity":"warning"`},
		"25-findings": {`"ran":false`, `did not read a.html: an .htmlvalidateignore`},
		"13-entries":  {`"key":"no-inline-style","on":true,"severity":"error"`},
		"39-build":    {`{"rule":"r.two","what":"leaving out","folders":["apps/web"]`, `{"rule":"r.three","what":"leaving out","folders":["apps/web"]`, `{"rule":"r.seven","what":"leaving out","folders":["apps/web"]`, `{"rule":"r.six","what":"leaving out","folders":["apps/web/deep"]`},
		"31-build":    {`\"void-style\": \"off\"`, `\"warn\"`, `export default`, `"at":"/extends","form":"list"`},
	} {
		got := answered(t, name)
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("%s: %s is not in %s", name, w, got)
			}
		}
	}
}

// TestKeyStaysOn: a key that another rule still needs is never switched off in a package below.
func TestKeyStaysOn(t *testing.T) {
	for _, name := range []string{"38-build", "39-build"} {
		got := answered(t, name)
		for _, key := range []string{"no-dup-id", "void-style", "no-trailing-whitespace"} {
			if strings.Contains(got, `\"`+key+`\": \"off\"`) {
				t.Errorf("%s: %s is switched off: %s", name, key, got)
			}
		}
		if name == "39-build" && strings.Contains(got, `\"no-inline-style\": \"off\"`) {
			t.Errorf("%s: no-inline-style is switched off: %s", name, got)
		}
	}
}

// TestConfigRefused holds the configs the plan does not take.
func TestConfigRefused(t *testing.T) {
	for name, config := range map[string][]wire.Config{
		"a flat config":       conf("html-validate.config.mjs", "export default []"),
		"an import beside it": conf(".htmlvalidate.mjs", `import a from "./a.mjs"; export default a`),
		"a second config":     append(conf(".htmlvalidate.js", rc), conf(".htmlvalidate.json", rc)...),
		"a path outside":      conf("../.htmlvalidate.json", rc),
		"no bytes":            {{Path: ".htmlvalidate.json"}},
	} {
		if _, err := configPath(config); err == nil {
			t.Errorf("%s is taken", name)
		}
	}
	if got, err := configPath(append(conf("package.json", "{}"), conf(".htmlvalidate.json", rc)...)); err != nil || got != ".htmlvalidate.json" {
		t.Errorf("a package.json beside the config: %q, %v", got, err)
	}
}

// TestNotRun holds the runs that must not read as a clean file.
func TestNotRun(t *testing.T) {
	for name, run := range map[string]wire.Result{
		"no report":            ran(0, "", ""),
		"a null report":        ran(0, "null", ""),
		"a failure, no report": ran(1, "[]", "boom"),
		"another file":         ran(1, `[{"filePath":"/scratch/b.html","messages":[]}]`, ""),
		"another exit":         ran(2, "[]", ""),
	} {
		got, err := HTMLValidate{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), ran(0, printdd, ""), ran(0, dumpPage, ""), run), Fixtures: []string{page}})
		if err != nil || got.Ran {
			t.Errorf("%s: ran %v, %v", name, got.Ran, err)
		}
	}
}

// TestRefusals holds the entries and the build requests that are refused.
func TestRefusals(t *testing.T) {
	for name, printed := range map[string]string{"no rules": `{}`, "an unknown severity": `{"rules":{"x":"loud"}}`, "three members": `{"rules":{"x":[2,{},{}]}}`} {
		if _, err := (HTMLValidate{}).Entries(wire.EntriesRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), ran(0, printed, "")), Target: "source"}); err == nil {
			t.Errorf("%s is read", name)
		}
	}
	for name, e := range map[string]wire.PresetEntry{
		"a value": {Key: "a", Target: "source", Value: wire.Value("true")},
		"info":    {Key: "a", Target: "source", Severity: wire.SeverityInfo},
	} {
		if _, err := (HTMLValidate{}).Build(asking(e)); err == nil {
			t.Errorf("%s is written", name)
		}
	}
}

// TestHidden: what changes a report and is no rule's own setting is shown in the options of the rules that are on, or
// refused by name, and build does not write what is shown.
func TestHidden(t *testing.T) {
	read := func(printed string) (wire.EntriesResponse, error) {
		return HTMLValidate{}.Entries(wire.EntriesRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), ran(0, printed, "")), Target: "source"})
	}
	rules := `"rules":{"a":2,"b":[1,{"relaxed":true}],"c":0}`
	for want, printed := range map[string]string{
		"transform":      `{"transform":{"\\.html$":"x"},` + rules + `}`,
		"plugins":        `{"plugins":["x"],` + rules + `}`,
		"bogus":          `{"bogus":1,` + rules + `}`,
		"./elements.js":  `{"elements":["html5","./elements.js"],` + rules + `}`,
		"some-elements":  `{"elements":["some-elements"],` + rules + `}`,
		"neither a name": `{"elements":[1],` + rules + `}`,
	} {
		if _, err := read(printed); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v", want, err)
		}
	}
	for printed, want := range map[string][]string{
		`{"$schema":"s","root":true,"extends":[],"plugins":[],"transform":{},"elements":["html5"],` + rules + `}`: {``, `{"relaxed":true}`, ``},
		`{"elements":["html5",{"my-el":{"flow":true}}],` + rules + `}`: {
			`{"configElements":["html5",{"my-el":{"flow":true}}]}`, `{"configElements":["html5",{"my-el":{"flow":true}}],"relaxed":true}`, ``},
		`{"elements":[],"aria":"1.3",` + rules + `}`: {
			`{"configAria":"1.3","configElements":[]}`, `{"configAria":"1.3","configElements":[],"relaxed":true}`, ``},
	} {
		got, err := read(printed)
		if err != nil || len(got.Entries) != 3 {
			t.Fatalf("%s: %v", printed, err)
		}
		for i, e := range got.Entries {
			if string(e.Options) != want[i] {
				t.Errorf("%s: %s has options %s, want %s", printed, e.Key, e.Options, want[i])
			}
		}
	}
	for _, key := range []string{"configElements", "configAria"} {
		_, err := HTMLValidate{}.Build(asking(wire.PresetEntry{Key: "a", Target: "source", Options: wire.Value(`{"` + key + `":[],"relaxed":true}`)}))
		if err == nil || !strings.Contains(err.Error(), key) || !strings.Contains(err.Error(), "/packages/0/entries/0/options") {
			t.Errorf("%s: build took it, or did not name it: %v", key, err)
		}
	}
}

// TestParserError: html-validate stops reading a file it cannot parse, so the run did not check it.
func TestParserError(t *testing.T) {
	report := `[{"filePath":"/scratch/a.html","messages":[{"ruleId":"parser-error","severity":2,"message":"m","line":1,"column":1}]}]`
	got, err := HTMLValidate{}.Findings(wire.FindingsRequest{Gathered: gathered(conf(".htmlvalidate.json", "{}"), ran(0, printdd, ""), ran(0, dumpPage, ""), ran(1, report, "")), Fixtures: []string{"a.html"}})
	if err != nil || got.Ran || !strings.Contains(got.Why, "a.html") {
		t.Errorf("ran %v, why %q, %v", got.Ran, got.Why, err)
	}
}

// TestRunJudgesConfig: a run prints the config first, and does not check where the printed config takes findings
// away without a word, whether the project's file says so itself or a config it extends does.
func TestRunJudgesConfig(t *testing.T) {
	plan := func(round int, have ...wire.Result) (wire.PlanResponse, error) {
		return HTMLValidate{}.Plan(wire.PlanRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), have...), For: wire.ForRun, Target: "source", Round: round, Fixtures: []string{page}})
	}
	first, err := plan(0)
	if err != nil || first.Final || len(first.Steps) != 1 || !strings.Contains(strings.Join(first.Steps[0].Run.Argv, " "), "--print-config") {
		t.Fatalf("round 0: final %v, %v", first.Final, err)
	}
	// A file a step placed stays for the whole run, and gragas refuses a step that places it again.
	second, err := plan(1, ran(0, `{"rules":{}}`, ""))
	if err != nil || len(first.Steps[0].Run.Place) == 0 || len(second.Steps) != 2 || len(second.Steps[0].Run.Place) != 1 || second.Steps[0].Run.Place[0].Path != printedName || len(second.Steps[1].Run.Place) != 0 {
		t.Fatalf("round 1 places the printed config, once: %+v, %v", second.Steps, err)
	}
	for want, printed := range map[string]string{
		"plugins":       `{"plugins":["x"],"rules":{}}`,
		"transform":     `{"transform":{"\\.html$":"x"},"rules":{}}`,
		"./elements.js": `{"elements":["./elements.js"],"rules":{}}`,
		"bogus":         `{"bogus":1,"rules":{}}`,
	} {
		if _, err := plan(1, ran(0, printed, "")); err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "to run the check") {
			t.Errorf("%s: %v", want, err)
		}
	}
	if _, err := plan(1, ran(1, "", "bad config")); err == nil || !strings.Contains(err.Error(), "bad config") {
		t.Errorf("a config that was not printed: %v", err)
	}
	got, err := plan(1, ran(0, `{"plugins":[],"transform":{},"elements":["html5",{"my-el":{}}],"aria":"1.3","rules":{}}`, ""))
	if err != nil || !got.Final || len(got.Steps) != 2 || !strings.Contains(strings.Join(got.Steps[1].Run.Argv, " "), "--formatter json") {
		t.Errorf("round 1 of a config that hides nothing: final %v, %v", got.Final, err)
	}
}

// asking is a build request of one entry of the root package.
func asking(e wire.PresetEntry) wire.BuildRequest {
	return wire.BuildRequest{ToolVersion: "11.29.0", Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: e}}}}}
}

// TestChangedOptions: a changed value that is an options object is what the built file holds for the rule, which is
// what compare offers the project to keep. Any other changed value is named as not done.
func TestChangedOptions(t *testing.T) {
	req := asking(wire.PresetEntry{Key: "long-title", Target: "source", Severity: wire.SeverityError, Options: wire.Value(`{"maxlength":70}`)})
	req.Packages[0].Entries[0].Rules = []string{"r.title"}
	for value, want := range map[string]string{`{"maxlength":90}`: `"maxlength": 90`, "90": `"maxlength": 70`} {
		req.Changed = []wire.RuleChange{{Rule: "r.title", Key: "long-title", Target: "source", Value: wire.Value(value), Folders: []string{}}}
		got, err := HTMLValidate{}.Build(req)
		if err != nil || len(got.Files) != 1 || !strings.Contains(got.Files[0].Text, want) {
			t.Fatalf("changed to %s: %+v, %v", value, got.Files, err)
		}
		if object := value != "90"; object != (len(got.NotDone) == 0) {
			t.Errorf("changed to %s: not done %+v", value, got.NotDone)
		}
	}
}

// TestChangeWords: a change build can't make is named in the word gragas reads: change where the plugin can give it
// nowhere, change-folder where it can't in the folder named or no entry holds the rule. Risk: check does not say the
// rule is not checked at the pin's value.
func TestChangeWords(t *testing.T) {
	object := wire.Value(`{"maxlength":90}`)
	for name, c := range map[string]struct {
		change wire.RuleChange
		want   string
	}{
		"no options object": {wire.RuleChange{Rule: "r.title", Value: wire.Value("90"), Folders: []string{}}, "change"},
		"a folder below":    {wire.RuleChange{Rule: "r.title", Value: object, Folders: []string{"sub"}}, "change-folder"},
		"no entry":          {wire.RuleChange{Rule: "r.other", Value: object, Folders: []string{}}, "change-folder"},
	} {
		req := asking(wire.PresetEntry{Key: "long-title", Target: "source", Severity: wire.SeverityError})
		req.Packages[0].Entries[0].Rules = []string{"r.title"}
		c.change.Key, c.change.Target = "long-title", "source"
		req.Changed = []wire.RuleChange{c.change}
		got, err := HTMLValidate{}.Build(req)
		if err != nil || len(got.NotDone) != 1 || got.NotDone[0].What != c.want {
			t.Errorf("%s: not done %+v, %v, want %s", name, got.NotDone, err, c.want)
		}
	}
}

// TestPlanOfBuilt: a config that names a built file has it read for the print, and a findings run refuses it.
func TestPlanOfBuilt(t *testing.T) {
	for name, text := range map[string]string{
		".htmlvalidate.json": `{"extends":["./.gragas/presets/html-validate/.htmlvalidate.mjs"]}`,
		".htmlvalidate.mjs":  `export default { extends: ["./.gragas/presets/html-validate/.htmlvalidate.mjs"] };`,
	} {
		req := wire.PlanRequest{Gathered: gathered(conf(name, text)), For: wire.ForConfig, Target: "source"}
		got, err := HTMLValidate{}.Plan(req)
		if err != nil || len(got.Steps) != 2 || got.Steps[0].Read == nil || got.Steps[0].Read.Glob != builtPath {
			t.Errorf("%s: %+v, %v", name, got.Steps, err)
		}
		req.For, req.Fixtures = wire.ForRun, []string{page}
		if _, err := (HTMLValidate{}).Plan(req); err == nil || !strings.Contains(err.Error(), presetsDir) {
			t.Errorf("%s: a findings run takes it: %v", name, err)
		}
	}
}

// TestEntriesOfBuiltBelow: entries reads every file build writes at the path build gives it, a package's below the root
// too, which is how the built files are read back. Any other config below the root stays refused, and a plan takes none.
func TestEntriesOfBuiltBelow(t *testing.T) {
	var built struct {
		OK wire.BuildResponse
	}
	if err := json.Unmarshal([]byte(answered(t, twoPackages)), &built); err != nil {
		t.Fatal(err)
	}
	entries := func(config []wire.Config) error {
		_, err := HTMLValidate{}.Entries(wire.EntriesRequest{Gathered: gathered(config, ran(0, printdd, "")), Target: "source"})
		return err
	}
	read := []string{}
	for _, f := range built.OK.Files {
		if f.Role != wire.RoleBuilt {
			continue
		}
		read = append(read, f.Path)
		if err := entries(conf(f.Path, f.Text)); err != nil {
			t.Errorf("%s: %v", f.Path, err)
		}
	}
	if want := []string{".htmlvalidate.mjs", "apps/api/.htmlvalidate.mjs", "apps/web/.htmlvalidate.mjs"}; !slices.Equal(read, want) {
		t.Fatalf("case %s writes %q, want %q", twoPackages, read, want)
	}
	if err := entries(conf("apps/web/.htmlvalidate.json", rc)); err == nil {
		t.Error("a project's config below the root is read")
	}
	req := wire.PlanRequest{Gathered: gathered(conf("apps/web/.htmlvalidate.mjs", "export default {}")), For: wire.ForRun, Target: "source", Fixtures: []string{page}}
	if _, err := (HTMLValidate{}).Plan(req); err == nil {
		t.Error("a run takes a config below the root")
	}
}
