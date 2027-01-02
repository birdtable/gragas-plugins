package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// written is the built file of a policy named name, as a read brings it.
func written(name string) wire.File {
	return file(presetsDir+"/"+name+".rego", header(said{Severity: wire.SeverityError})+"package gragas."+name+"\n\ndeny contains \"x\" if input.bad\n")
}

func ran(stdout string) wire.Result {
	exit := 0
	return wire.Result{Round: 1, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Files: []wire.File{}}
}

func TestTheRulebooksRunStandsApartFromTheProjects(t *testing.T) {
	config := []wire.Config{conf(configFile, "policy = \".gragas/presets/conftest\"\nno-fail = true\n")}
	got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, read(0, 0, written("a"), written("b"))),
		For: wire.ForRun, Target: "config", Round: 1, Fixtures: []string{"--no-fail.json", "f.yml"}})
	if err != nil || len(got.Steps) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	argv := got.Steps[0].Run.Argv
	for _, want := range []string{"--capabilities", "--show-builtin-errors", "--no-fail=false", "--suppress-exceptions=false",
		"--quiet=false", "--ignore=", "--data=", "--update=", "--all-namespaces", "--parser=", "--combine",
		"{scratch}/" + presetsDir + "/a.rego", "{scratch}/" + presetsDir + "/b.rego"} {
		if !slices.Contains(argv, want) {
			t.Errorf("no %s in %v", want, argv)
		}
	}
	if end := slices.Index(argv, "--"); end < 0 || !slices.Equal(argv[end+1:], []string{"{scratch}/--no-fail.json", "{scratch}/f.yml"}) {
		t.Errorf("the files do not stand after --: %v", argv)
	}
	if len(got.Steps[0].Run.Place) != 2 {
		t.Errorf("%d files placed", len(got.Steps[0].Run.Place))
	}
}

func TestAProofOverAFileTheScriptLeavesOutDidNotRun(t *testing.T) {
	if got, why := rulebookFindings([]built{{name: "a", severity: wire.SeverityError}}, nil, "/s", []string{"f.yml", "f.toml"}); !strings.Contains(why, "f.toml is none") {
		t.Errorf("%+v, %q", got, why)
	}
}

func TestAFailureOfAPolicyAtWarningDidNotRun(t *testing.T) {
	ours := []built{{name: "a", severity: wire.SeverityWarning}}
	runs := []wire.Result{ran(`[{"filename":"Combined","namespace":"gragas.a","successes":0,"failures":[{"msg":"bad","metadata":{"file":"/s/f"}}]}]`)}
	if got, why := rulebookFindings(ours, runs, "/s", []string{"f.yml"}); !strings.Contains(why, "a failure") {
		t.Errorf("%+v, %q", got, why)
	}
}

func TestARulebookPolicyThatCheckedNothingDidNotRun(t *testing.T) {
	ours := []built{{name: "a", severity: wire.SeverityError}}
	result := func(successes int, more string) []wire.Result {
		return []wire.Result{ran(`[{"filename":"Combined","namespace":"gragas.a","successes":` + strconv.Itoa(successes) + more + `}]`)}
	}
	failed := func(metadata string) []wire.Result {
		return result(0, `,"failures":[{"msg":"bad"`+metadata+`}]`)
	}
	for name, c := range map[string]struct {
		runs []wire.Result
		why  string
	}{
		"passed":             {result(1, ""), ""},
		"a warning at error": {result(0, `,"warnings":[{"msg":"w","metadata":{"file":"/s/f"}}]`), "a warning"},
		"nothing":            {result(0, ""), "checked nothing"},
		"an exception":       {result(1, `,"exceptions":[{"msg":"e"}]`), "exceptions"},
		"no result":          {[]wire.Result{ran(`[]`)}, "checked nothing"},
		"a run too few":      {nil, "runs"},
		"no file named":      {failed(""), "names no file"},
		"a file unasked":     {failed(`,"metadata":{"file":"/scratch/other.yml"}`), "names no file"},
	} {
		_, why := rulebookFindings(ours, c.runs, "/scratch", []string{"f.yml"})
		if (c.why == "") != (why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q, want %q", name, why, c.why)
		}
	}
	got, why := rulebookFindings(ours, failed(`,"metadata":{"file":"/scratch/f.yml"}`), "/scratch", []string{"f.yml"})
	if why != "" || len(got) != 1 || got[0].Key != "a" || got[0].Path != "f.yml" {
		t.Errorf("a failure: %+v, %q", got, why)
	}
}

func TestAFileOfTheRulebooksFolderIsTheRulebooks(t *testing.T) {
	good := written("a")
	if _, ours, err := split([]wire.Result{read(0, 0, good)}, nil); err != nil || len(ours) != 1 {
		t.Fatalf("%+v, %v", ours, err)
	}
	for name, f := range map[string]wire.File{
		"another name":  file(presetsDir+"/more.rego", good.Data.Text()),
		"no header":     file(presetsDir+"/a.rego", "package gragas.a\n"),
		"a folder down": file(presetsDir+"/x/a.rego", good.Data.Text()),
	} {
		if _, _, err := split([]wire.Result{read(0, 0, f)}, nil); err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
}

func TestThePlanHoldsTheCapabilities(t *testing.T) {
	text := string(capabilities)
	for _, gone := range []string{"http.send", "net.lookup_ip_addr", "opa.runtime", "rand.intn", "time.now_ns", "json.match_schema", "json.verify_schema", "parse_config"} {
		if strings.Contains(text, `"name":"`+gone) {
			t.Errorf("the capabilities allow %s", gone)
		}
	}
	if !strings.Contains(text, `"allow_net":[]`) || !strings.Contains(text, `"name":"count"`) {
		t.Error("the capabilities hold no empty allow_net, or no count")
	}
}

// placedOptions are the options Entries gives for the one policy build writes from given, under a mark line, after
// edit has changed the placed text.
func placedOptions(t *testing.T, given map[string]any, edit func(string) string) (map[string]any, error) {
	t.Helper()
	options, err := json.Marshal(given)
	if err != nil {
		t.Fatal(err)
	}
	entry := ruled("pinned", nil, "r.1")
	entry.Options = wire.Value(options)
	built, err := buildOf(wire.BuildRequest{Mark: "made"}, entry)
	if err != nil {
		t.Fatal(err)
	}
	placed := file(presetsDir+"/pinned.rego", edit(built.Files[0].Text))
	got, err := Conftest{}.Entries(wire.EntriesRequest{Gathered: gathered(nil, read(0, 0, placed)), Target: "config"})
	if err != nil {
		return nil, err
	}
	if len(got.Entries) != 1 {
		t.Fatalf("entries = %+v", got.Entries)
	}
	var back map[string]any
	if err := json.Unmarshal([]byte(got.Entries[0].Options), &back); err != nil {
		t.Fatalf("options = %q: %v", got.Entries[0].Options, err)
	}
	return back, nil
}

const pinnedText = "package gragas.pinned\n\ndeny contains \"<x>\" if input.bad"

func same(text string) string { return text }

// TestAPlacedPolicyReadsBackWithItsOptions: check holds the options of a placed policy against those of the rule's
// binding, so the entry gives back what build was handed: each key as stated, and none that was left out.
func TestAPlacedPolicyReadsBackWithItsOptions(t *testing.T) {
	for _, given := range []map[string]any{
		{"rego": pinnedText + "\n"},
		{"rego": pinnedText},
		{"rego": pinnedText + "\n\n# gragas-run: {}\n"},
		{"rego": pinnedText, "list": pnpmLicences},
		{"rego": pinnedText, "report": slices.Sorted(maps.Keys(reportFiles))[0]},
		{"rego": pinnedText, "today": true},
		{"rego": pinnedText, "read": readLines},
		{"rego": pinnedText, "list": "", "report": "", "today": false, "read": ""},
	} {
		back, err := placedOptions(t, given, same)
		if err != nil || !reflect.DeepEqual(back, given) {
			t.Errorf("options = %#v, %v, want %#v", back, err, given)
		}
	}
}

// TestAnEditedPlacedPolicyReadsBackOtherwise: the text is read from the file, so one changed character under an
// unchanged header gives other options, and a header build did not write is refused.
func TestAnEditedPlacedPolicyReadsBackOtherwise(t *testing.T) {
	given := map[string]any{"rego": pinnedText + "\n"}
	back, err := placedOptions(t, given, func(s string) string { return strings.Replace(s, "input.bad", "input.bar", 1) })
	if err != nil || reflect.DeepEqual(back, given) {
		t.Errorf("an edited text: options = %#v, %v", back, err)
	}
	const head = `{"severity":"error"`
	for _, header := range []string{
		head + `,"more":1}`,
		head + `,"options":{"rego":"x"}}`,
		head + `,"options":{"Today":true}}`,
		head + `,"options":{"list":"all"}}`,
		head + `,"options":{"today":"yes"}}`,
		head + `} {}`,
		head,
		`{}`,
	} {
		back, err := placedOptions(t, given, func(s string) string { return strings.Replace(s, head+"}", header, 1) })
		if err == nil {
			t.Errorf("the header %s: options = %#v, want refused", header, back)
		}
	}
}

// TestAPolicyOfTheConfigReadsBack: gragas hands a built file to entries in config, at its bare name, where no glob of
// the plan matches it. One that starts with the header build writes is the rulebook's, and gives its entry back.
func TestAPolicyOfTheConfigReadsBack(t *testing.T) {
	given := `{"rego":` + strconv.Quote(pinnedText) + `}`
	entry := ruled("pinned", nil, "r.1")
	entry.Options = wire.Value(given)
	made, err := buildOf(wire.BuildRequest{Mark: "made"}, entry)
	if err != nil {
		t.Fatal(err)
	}
	var config []wire.Config
	for _, f := range made.Files {
		config = append(config, conf(f.Path, f.Text))
	}
	entries := func(config []wire.Config, have ...wire.Result) ([]wire.Entry, error) {
		got, err := Conftest{}.Entries(wire.EntriesRequest{Gathered: gathered(config, have...), Target: "config"})
		return got.Entries, err
	}
	want := wire.Value(given)
	got, err := entries(config)
	if err != nil || len(got) != 1 || got[0].Key != "pinned" || got[0].Severity != wire.SeverityError || !sameOptions(got[0].Options, want) {
		t.Errorf("the built files: %+v, %v, want %+v", got, err, want)
	}

	text := made.Files[0].Text
	edited := strings.Replace(text, "input.bad", "input.bar", 1)
	if got, err := entries([]wire.Config{conf("pinned.rego", edited)}); err != nil || len(got) != 1 || sameOptions(got[0].Options, want) {
		t.Errorf("an edited text: %+v, %v", got, err)
	}
	// Neither a file without the header nor one in a folder is the rulebook's.
	for _, c := range []wire.Config{conf("pinned.rego", pinnedText), conf("x/pinned.rego", text), conf("pinned.txt", text)} {
		if got, err := entries([]wire.Config{c}); err != nil || len(got) != 0 {
			t.Errorf("%s: %+v, %v, want no entry", c.Path, got, err)
		}
	}
	for name, c := range map[string][]wire.Config{
		"another name":                   {conf("other.rego", text)},
		"no policy name":                 {conf("Pinned.rego", text)},
		"another package":                {conf("pinned.rego", strings.Replace(text, "gragas.pinned", "gragas.other", 1))},
		"a header build did not write":   {conf("pinned.rego", strings.Replace(text, `"error",`, `"error","more":1,`, 1))},
		"an option build does not write": {conf("pinned.rego", strings.Replace(text, `"error",`, `"error","options":{"list":"all"},`, 1))},
		"twice":                          {conf("pinned.rego", text), conf("pinned.rego", text)},
	} {
		if got, err := entries(c); err == nil || !strings.Contains(err.Error(), "pinned") && !strings.Contains(err.Error(), "other") && !strings.Contains(err.Error(), "Pinned") {
			t.Errorf("%s: %+v, %v, want refused", name, got, err)
		}
	}
	placed := read(0, 0, file(presetsDir+"/pinned.rego", text))
	if got, err := entries([]wire.Config{conf("pinned.rego", text)}, placed); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("handed in and placed: %+v, %v, want refused", got, err)
	}
	// A read at a bare path stays the project's own, whose package may not be the rulebook's.
	if got, err := entries(nil, read(0, 0, file("pinned.rego", text))); err == nil || !strings.Contains(err.Error(), "is the rulebook's") {
		t.Errorf("a read at a bare path: %+v, %v", got, err)
	}
}

func sameOptions(a, b wire.Value) bool {
	var x, y map[string]any
	return json.Unmarshal([]byte(a), &x) == nil && json.Unmarshal([]byte(b), &y) == nil && reflect.DeepEqual(x, y)
}

// TestTheFilesOfBuildReadBackAsItsEntries: the files 27-build records, handed to entries as gragas hands them, give
// back the entries build was asked with, each with its options.
func TestTheFilesOfBuildReadBackAsItsEntries(t *testing.T) {
	dir := filepath.Join(bundle, "testdata", "cases", "27-build")
	var asked struct {
		Body wire.BuildRequest `json:"body"`
	}
	var answered struct {
		OK wire.BuildResponse `json:"ok"`
	}
	for name, into := range map[string]any{"request.json": &asked, "response.json": &answered} {
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	var config []wire.Config
	for _, f := range answered.OK.Files {
		config = append(config, conf(f.Path, f.Text))
	}
	got, err := Conftest{}.Entries(wire.EntriesRequest{Gathered: gathered(config), Target: "config"})
	if err != nil {
		t.Fatal(err)
	}
	var want []wire.BuildEntry
	for _, p := range asked.Body.Packages {
		want = append(want, p.Entries...)
	}
	if len(want) == 0 || len(got.Entries) != len(want) {
		t.Fatalf("entries = %+v, want those of %+v", got.Entries, want)
	}
	for i, w := range want {
		if e := got.Entries[i]; e.Key != w.Key || e.Severity != w.Severity || !sameOptions(e.Options, w.Options) {
			t.Errorf("entry = %+v, want %+v", e, w)
		}
	}
}

// TestBuildTakesNoOtherSpelling: Go's decoder takes a key in any casing, and the header would then state one that
// Entries refuses.
func TestBuildTakesNoOtherSpelling(t *testing.T) {
	for _, options := range []map[string]any{
		{"Rego": pinnedText},
		{"rego": pinnedText, "Today": true},
		{"rego": pinnedText, "READ": readLines},
	} {
		if _, err := buildOf(wire.BuildRequest{}, ruled("pinned", options, "r.1")); err == nil || !strings.Contains(err.Error(), "beside it") {
			t.Errorf("%v: %v, want refused", options, err)
		}
	}
}

// TestAProofsPlanAndFindingsTakeThePoliciesOfTheConfig: prove hands the built files as config and places no policy, so
// the reads of the policies' folders give nothing.
func TestAProofsPlanAndFindingsTakeThePoliciesOfTheConfig(t *testing.T) {
	for name, read := range map[string]string{"parsed": "", "lines": readLines} {
		entry := ruled("pinned", nil, "r.1")
		entry.Options = wire.Value(`{"rego":` + strconv.Quote(pinnedText) + `,"read":` + strconv.Quote(read) + `}`)
		made, err := buildOf(wire.BuildRequest{Mark: "made"}, entry)
		if err != nil {
			t.Fatal(name, err)
		}
		var config []wire.Config
		for _, f := range made.Files {
			config = append(config, conf(f.Path, f.Text))
		}
		fixtures := []string{"f.yml"}
		plan := func(round int, have ...wire.Result) []wire.Step {
			t.Helper()
			got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "config",
				Round: round, Fixtures: fixtures})
			if err != nil {
				t.Fatal(name, err)
			}
			return got.Steps
		}
		var steps []wire.Step
		if read == readLines {
			if first := plan(1); len(first) != 1 || first[0].Read == nil || first[0].Read.Glob != "f.yml" {
				t.Fatalf("%s: the round that reads the fixtures: %+v", name, first)
			}
			steps = plan(2, wire.Result{Round: 1, Kind: wire.KindRead, Files: []wire.File{file("f.yml", "a: 1\n")}})
		} else {
			steps = plan(1)
		}
		if len(steps) != 1 || steps[0].Run == nil || !slices.Contains(steps[0].Run.Argv, "{scratch}/pinned.rego") ||
			slices.ContainsFunc(steps[0].Run.Argv, func(a string) bool { return strings.HasSuffix(a, "/policy") }) {
			t.Fatalf("%s: the run over the handed policy: %+v", name, steps)
		}
		got, err := Conftest{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(
			`[{"filename":"Combined","namespace":"gragas.pinned","successes":0,"failures":[{"msg":"bad","metadata":{"file":"/scratch/f.yml"}}]}]`)),
			Fixtures: fixtures})
		if err != nil || !got.Ran || len(got.Findings) != 1 || got.Findings[0].Key != "pinned" {
			t.Errorf("%s: %+v, %v", name, got, err)
		}
		got, err = Conftest{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(`[]`)), Fixtures: []string{"notes.toml"}})
		if read == "" && (err != nil || got.Ran || !strings.Contains(got.Why, "notes.toml is none")) {
			t.Errorf("%s over TOML: %+v, %v", name, got, err)
		}
	}
}

// A proof leaves a fixture with the name of a config file out of its folder, where the policy then stands.
func TestAFixtureNamedAsAHandedPolicyIsRefused(t *testing.T) {
	for _, read := range []string{"", readLines} {
		entry := ruled("pinned", nil, "r.1")
		entry.Options = wire.Value(`{"rego":` + strconv.Quote(pinnedText) + `,"read":` + strconv.Quote(read) + `}`)
		made, err := buildOf(wire.BuildRequest{}, entry)
		if err != nil {
			t.Fatal(err)
		}
		var config []wire.Config
		for _, f := range made.Files {
			config = append(config, conf(f.Path, f.Text))
		}
		for _, name := range []string{"pinned.rego", "Pinned.rego"} {
			round, have := 1, []wire.Result{}
			if read == readLines {
				round, have = 2, []wire.Result{{Round: 1, Kind: wire.KindRead, Files: []wire.File{file(name, pinnedText)}}}
			}
			got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "config",
				Round: round, Fixtures: []string{name}})
			if err == nil || !strings.Contains(err.Error(), "loads policy files from") {
				t.Errorf("%q, %s: %+v, %v, want refused", read, name, got, err)
			}
		}
	}
}

// A round holds 16 steps, so more fixtures are read by their folders. The root's read gives the handed files too, which
// gragas wrote there.
func TestAProofOverMoreFilesThanARoundReadsThemByFolder(t *testing.T) {
	entry := ruled("pinned", nil, "r.1")
	entry.Options = wire.Value(`{"rego":` + strconv.Quote(pinnedText) + `,"read":"lines"}`)
	made, err := buildOf(wire.BuildRequest{}, entry)
	if err != nil {
		t.Fatal(err)
	}
	var config []wire.Config
	var atRoot, below []wire.File
	var fixtures []string
	for _, f := range made.Files {
		config = append(config, conf(f.Path, f.Text))
		atRoot = append(atRoot, file(f.Path, f.Text))
	}
	for i := range 17 {
		name, in := "f"+strconv.Itoa(i)+".yml", &atRoot
		if i >= 9 {
			name, in = "sub/"+name, &below
		}
		*in = append(*in, file(name, "a: 1\n"))
		fixtures = append(fixtures, name)
	}
	plan := func(round int, have ...wire.Result) []wire.Step {
		t.Helper()
		got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, have...), For: wire.ForRun, Target: "config",
			Round: round, Fixtures: fixtures})
		if err != nil {
			t.Fatal(err)
		}
		return got.Steps
	}
	first := plan(1)
	if len(first) != 2 || first[0].Read == nil || first[0].Read.Glob != "*" || first[1].Read == nil || first[1].Read.Glob != "sub/*" {
		t.Fatalf("the reads: %+v", first)
	}
	have := []wire.Result{{Round: 1, Kind: wire.KindRead, Files: atRoot}, {Round: 1, Step: 1, Kind: wire.KindRead, Files: below}}
	steps := plan(2, have...)
	if len(steps) != 1 || steps[0].Run == nil {
		t.Fatalf("one run: %+v", steps)
	}
	var doc []struct {
		Path string `json:"path"`
	}
	for _, p := range steps[0].Run.Place {
		if p.Path == placedDocument {
			if err := json.Unmarshal(p.Data.Data, &doc); err != nil {
				t.Fatal(err)
			}
		}
	}
	var held, want []string
	for _, d := range doc {
		held = append(held, d.Path)
	}
	for _, f := range fixtures {
		want = append(want, "./"+f)
	}
	slices.Sort(want)
	if !slices.Equal(held, want) {
		t.Errorf("the document holds %v", held)
	}
	result := ran(`[{"filename":"Combined","namespace":"gragas.pinned","successes":1}]`)
	result.Round = 2
	got, err := Conftest{}.Findings(wire.FindingsRequest{Gathered: gathered(config, append(have, result)...), Fixtures: fixtures})
	if err != nil || !got.Ran || len(got.Findings) != 0 {
		t.Errorf("findings: %+v, %v", got, err)
	}

	folders := []string{}
	for i := range 17 {
		folders = append(folders, "d"+strconv.Itoa(i)+"/f.yml")
	}
	if got, err := fixtureReads(folders); err == nil || !strings.Contains(err.Error(), "16 folders at most") {
		t.Errorf("17 folders: %+v, %v", got, err)
	}
}

// An example folder's files are handed to the one run together, today.json with the day the folder holds, and a
// finding stands at the file the policy names. What the policy says of a day or a report is Conftest's to answer.
func TestAProofOverAFolderHandsItsFilesToOneRun(t *testing.T) {
	for _, c := range []struct {
		policy, at string
		files      []string
	}{
		{"exemption_dates", "exemptions.json", []string{"exemptions.json", "today.json"}},
		{"tests_go", "report-go.json", []string{"package.json", "report-go.json"}},
	} {
		text, err := os.ReadFile("testdata/reports/" + c.policy + ".rego")
		if err != nil {
			t.Fatal(err)
		}
		made, err := buildOf(wire.BuildRequest{}, ruled(c.policy, map[string]any{"rego": string(text)}, "r.1"))
		if err != nil {
			t.Fatal(c.policy, err)
		}
		var config []wire.Config
		for _, f := range made.Files {
			config = append(config, conf(f.Path, f.Text))
		}
		got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config), For: wire.ForRun, Target: "config",
			Round: 1, Fixtures: c.files})
		if err != nil || len(got.Steps) != 1 || got.Steps[0].Run == nil {
			t.Fatalf("%s: one run: %+v, %v", c.policy, got, err)
		}
		argv := got.Steps[0].Run.Argv
		want := []string{"{scratch}/" + c.files[0], "{scratch}/" + c.files[1]}
		if end := slices.Index(argv, "--"); end < 0 || !slices.Equal(argv[end+1:], want) {
			t.Errorf("%s: the run is handed %v, want %v", c.policy, argv, want)
		}
		result := `{"filename":"Combined","namespace":"gragas.` + c.policy + `",`
		for name, answer := range map[string]struct {
			out  string
			want []string
		}{
			"red":   {`[` + result + `"successes":0,"failures":[{"msg":"bad","metadata":{"file":"/scratch/` + c.at + `"}}]}]`, []string{c.at}},
			"clean": {`[` + result + `"successes":1}]`, nil},
		} {
			found, err := Conftest{}.Findings(wire.FindingsRequest{Gathered: gathered(config, ran(answer.out)), Fixtures: c.files})
			var at []string
			for _, f := range found.Findings {
				at = append(at, f.Path)
			}
			if err != nil || !found.Ran || !slices.Equal(at, answer.want) {
				t.Errorf("%s, %s: %+v, %v", c.policy, name, found, err)
			}
		}
	}
}
