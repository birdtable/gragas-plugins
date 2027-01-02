package main

import (
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func builtOf(t *testing.T, stands string, packages ...packageEntries) string {
	t.Helper()
	got, err := buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", StandsAt: stands, Packages: packages})
	if err != nil {
		t.Fatal(err)
	}
	return got.Files[0].Text
}

// TestTheBuiltFileLeavesPlacedAndConfigFilesAlone: gragas's placed files are ignored, and the rule against a default
// export is off in ESLint's own config file, at the root and in each package's folder, and nowhere else.
func TestTheBuiltFileLeavesPlacedAndConfigFilesAlone(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	off := `"rules": {` + "\n      " + `"import-x/no-default-export": "off"`
	text := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}}, packageEntries{Folder: "apps/[web]", Entries: []packageEntry{modules}})
	for _, want := range []string{
		"export default [\n  {\n    \"ignores\": [\n      \".gragas/presets/**\",\n      \"**/vendor/**\",\n      \"**/.venv/**\"\n    ]\n  },",
		"\"files\": [\n      \"apps/\\\\[web\\\\]/eslint.config.{js,mjs,cjs,ts,mts,cts}\",\n      \"eslint.config.{js,mjs,cjs,ts,mts,cts}\"\n    ],\n    " + off,
	} {
		if !strings.Contains(text, want) {
			t.Errorf("want %s in:\n%s", want, text)
		}
	}
	// the read leaves both objects out, an escaped folder among them
	if left := string(ownObjects.ReplaceAll([]byte(text), nil)); strings.Contains(left, "eslint.config") || strings.Contains(left, ".gragas") {
		t.Errorf("left for the read:\n%s", left)
	}
	other := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{ofPackage("no-var", nil, nil, []string{"vars"})}})
	if strings.Contains(other, "eslint.config") || !strings.Contains(other, ".gragas/presets/**") {
		t.Errorf("a build without the rule:\n%s", other)
	}
	if empty := builtOf(t, ""); strings.Contains(empty, ".gragas") {
		t.Errorf("a build of nothing:\n%s", empty)
	}
}

// TestEveryGlobCountsFromTheRootAndTheLineSaysSo: a glob that does not begin with a folder's name can still name
// files there, so none is cut or dropped, and ESLint's line at the root imports the built file from the root.
func TestEveryGlobCountsFromTheRootAndTheLineSaysSo(t *testing.T) {
	entry := ofPackage("no-var", nil, []string{"*/src/**", "{svc,web}/**"}, []string{"vars"})
	got, err := buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", Mark: "Generated.", StandsAt: "", Packages: []packageEntries{{Folder: "", Entries: []packageEntry{entry}}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"*/src/**"`, `"{svc,web}/**"`} {
		if !strings.Contains(got.Files[0].Text, want) {
			t.Errorf("want %s in:\n%s", want, got.Files[0].Text)
		}
	}
	line := wire.AddLine{File: builtPath, Form: wire.FormModule, Target: "./.gragas/presets/eslint/eslint.config.mjs"}
	if len(got.Lines) != 1 || got.Lines[0] != line {
		t.Errorf("the line: %+v", got.Lines)
	}
	// stands_at says where the built file lies, and cuts no glob
	if below := builtOf(t, "svc", packageEntries{Folder: "", Entries: []packageEntry{entry}}); below != got.Files[0].Text {
		t.Errorf("another file for a folder below:\n%s", below)
	}
}

// TestAProjectInAFolderKeepsEveryGlobItWrote: in files and in exempt alike, no glob is cut or dropped for not
// beginning with the folder the project stands in.
func TestAProjectInAFolderKeepsEveryGlobItWrote(t *testing.T) {
	globs := []string{"*/src/**", "{svc,web}/**"}
	in := ofPackage("no-var", nil, globs, []string{"vars"})
	out := ofPackage("no-debugger", nil, []string{"lib/**"}, []string{"debug"})
	out.Exempt = globs
	text := builtOf(t, "svc", packageEntries{Folder: "", Entries: []packageEntry{in, out}})
	for _, want := range []string{
		`["*/src/**", "**/*.`, `["{svc,web}/**", "**/*.`,
		`"ignores": [` + "\n      " + `"*/src/**",` + "\n      " + `"{svc,web}/**"` + "\n    ]",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("want %s in:\n%s", want, text)
		}
	}
}

// readOver is the read of a project that takes the built text and adds own after it: its entries and the files probed.
func readOver(t *testing.T, built, own string) (entries []wire.Entry, probed []string) {
	t.Helper()
	return readPrinting(t, built, own, func(probe string) string {
		if own != "" && strings.HasPrefix(probe, "src/") {
			return `{"rules":{"` + defaultExportRule + `":[0]}}`
		}
		return `{"rules":{"` + defaultExportRule + `":[2]}}`
	})
}

// readPrinting is readOver with what ESLint prints for each file probed.
func readPrinting(t *testing.T, built, own string, print func(probe string) string) (entries []wire.Entry, probed []string) {
	t.Helper()
	return readConfig(t, taking(own), built, print)
}

// taking is a config that takes the built file and adds own after it.
func taking(own string) string {
	return "import preset from \"" + builtTarget + "\";\n\nexport default [...preset" + own + "];\n"
}

// readConfig is the read of a config of the text, beside which the built file lies.
func readConfig(t *testing.T, text, built string, print func(probe string) string) (entries []wire.Entry, probed []string) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	config := []wire.Config{{Path: builtPath, Data: &wire.Bytes{Data: []byte(text)}}}
	var have []wire.Result
	for round := range rounds {
		plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range plan.Steps {
			if s.Read != nil {
				have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}})
				continue
			}
			probe, zero := s.Run.Place[0].Path, 0
			probed = append(probed, probe)
			printed := print(probe)
			// no config names a file of an ignored folder
			if strings.HasPrefix(probe, ".gragas/") {
				printed = "undefined"
			}
			have = append(have, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(printed)}})
		}
		if plan.Final {
			break
		}
	}
	out, err := p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: config, Have: have}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	return out.Entries, probed
}

// TestAProjectThatTakesTheBuiltFileHasNoLooseningOfItsOwn: the read places no probe for what the build says of placed
// and config files and names no pattern of it, and a project that switches the rule off under src is still told.
func TestAProjectThatTakesTheBuiltFileHasNoLooseningOfItsOwn(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}}, packageEntries{Folder: "apps/web", Entries: []packageEntry{modules}})
	read := func(own string) ([]wire.Entry, []string) { return readOver(t, built, own) }

	entries, probed := read("")
	if len(entries) != 1 || entries[0].Key != defaultExportRule || !entries[0].On || len(entries[0].Options) != 0 {
		t.Errorf("the built file alone: %+v", entries)
	}
	for _, probe := range probed {
		if strings.HasPrefix(probe, ".gragas/") {
			t.Errorf("a probe in gragas's folder: %s", probe)
		}
	}

	entries, _ = read(`, { files: ["src/**"], rules: { "import-x/no-default-export": "off" } }`)
	if len(entries) != 1 || string(entries[0].Options) != `{"scope.notFor":["src/"]}` {
		t.Errorf("switched off under src: %+v", entries)
	}
}

// TestABuiltFileChangedByHandIsReadAsAnyOtherIs: only the objects build can write are left out of the read. A pattern
// put there by hand is named, even where the project's own config turns the rule on again for the root's files.
func TestABuiltFileChangedByHandIsReadAsAnyOtherIs(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}})
	// each as it stands in the file, and a part of it that the read names
	for _, c := range [][2]string{{`!x/`, "!x/"}, {`**/`, "**/"}, {`\u0021x/`, "x/"}, {`\x21x/`, "x/"}} {
		pattern := c[0] + configFiles
		changed := strings.Replace(built, "\n];", ",\n  {\n    \"files\": [\n      "+"\""+pattern+"\"\n    ],\n    \"rules\": {\n      "+quote(defaultExportRule)+": \"off\"\n    }\n  }\n];", 1)
		if changed == built {
			t.Fatalf("no end of the array in:\n%s", built)
		}
		entries, _ := readOver(t, changed, `, { files: ["*.js", "*.ts"], rules: { "import-x/no-default-export": "error" } }`)
		if !slices.ContainsFunc(entries, func(e wire.Entry) bool { return strings.Contains(string(e.Options), c[1]) }) {
			t.Errorf("%s is not named: %+v", pattern, entries)
		}
	}
}

// TestWhatStandsAroundAnObjectLeftOutDoesNotJoin: an object left out of the read leaves an object in its place, so a
// "/" before it and a "*" after it do not become the start of a comment that hides what follows.
func TestWhatStandsAroundAnObjectLeftOutDoesNotJoin(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}})
	own := ownObjects.FindString(built[strings.Index(built, configFiles)-40:])
	if !strings.Contains(own, configFiles) {
		t.Fatalf("no object of the config files in:\n%s", built)
	}
	changed := strings.Replace(built, "\n];", ",\n  1 /"+own+"* 1,\n  { files: [\"!x/"+configFiles+"\"], rules: { "+quote(defaultExportRule)+": \"off\" } },\n  /* a later comment */\n];", 1)
	entries, _ := readOver(t, changed, `, { files: ["*.js"], rules: { "import-x/no-default-export": "error" } }`)
	if changed == built {
		t.Fatalf("no end of the array in:\n%s", built)
	}
	if !slices.ContainsFunc(entries, func(e wire.Entry) bool { return strings.Contains(string(e.Options), "!x/"+configFiles) }) {
		t.Errorf("switched off by a pattern behind the object: %+v", entries)
	}
}

// TestACommentBeforeAnObjectLeftOutEndsWithItsLine: a "//" right before the object does not run on over what follows it.
func TestACommentBeforeAnObjectLeftOutEndsWithItsLine(t *testing.T) {
	modules := ofPackage(defaultExportRule, nil, nil, []string{"modules"})
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{modules}})
	own := ownObjects.FindString(built[strings.Index(built, configFiles)-40:])
	changed := strings.Replace(built, "\n];", ",\n//"+own+", { files: [\"!x/"+configFiles+"\"], rules: { "+quote(defaultExportRule)+": \"off\" } },\n];", 1)
	if !strings.Contains(own, configFiles) || changed == built {
		t.Fatalf("no object of the config files, or no end of the array, in:\n%s", built)
	}
	entries, _ := readOver(t, changed, `, { files: ["*.js"], rules: { "import-x/no-default-export": "error" } }`)
	if !slices.ContainsFunc(entries, func(e wire.Entry) bool { return strings.Contains(string(e.Options), "!x/"+configFiles) }) {
		t.Errorf("switched off by a pattern behind the object: %+v", entries)
	}
}

// TestWhatESLintIgnoresByItselfIsNoScope: a config that writes ESLint's own ignores out leaves nothing of the project's
// out, so its read holds no more than it does without them.
func TestWhatESLintIgnoresByItselfIsNoScope(t *testing.T) {
	built := builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{ofPackage(defaultExportRule, nil, nil, []string{"modules"})}})
	bare, _ := readOver(t, built, "")
	entries, _ := readOver(t, built, `, globalIgnores(["**/node_modules/", "**/node_modules/**", ".git/", "**/.git/**"])`)
	if !reflect.DeepEqual(entries, bare) {
		t.Errorf("%+v, want %+v", entries, bare)
	}
}

// leakedRule is a rule that releaseBuilt holds at warn, with no say over the tests.
const leakedRule = "@eslint-react/no-leaked-conditional-rendering"

// releaseBuilt is a built file whose own objects say what two rules are not held to, one by the object build writes
// for ESLint's config files and one by the exception of an entry, and the options of the two rules in the read of a
// config of a text beside it.
func releaseBuilt(t *testing.T) (built string, options func(text string) map[string]string) {
	t.Helper()
	leaked := ofPackage(leakedRule, nil, nil, []string{"conditions"})
	leaked.Severity, leaked.Exempt = wire.SeverityWarning, []string{"**/*.test.*"}
	built = builtOf(t, "", packageEntries{Folder: "", Entries: []packageEntry{ofPackage(defaultExportRule, nil, nil, []string{"modules"}), leaked}})
	print := func(string) string { return `{"rules":{"` + defaultExportRule + `":[2],"` + leakedRule + `":[1]}}` }
	return built, func(text string) map[string]string {
		entries, _ := readConfig(t, text, built, print)
		out := map[string]string{}
		for _, e := range entries {
			if e.Key == defaultExportRule || e.Key == leakedRule {
				out[e.Key] = string(e.Options)
			}
		}
		if len(out) != 2 {
			t.Fatalf("the two rules in %+v", entries)
		}
		return out
	}
}

// TestTheBuiltFileReadAloneAndTakenReadTheSame: gragas holds a project to what the read of the built file alone
// answers, so a project that takes the file and adds nothing has the same options for each rule.
func TestTheBuiltFileReadAloneAndTakenReadTheSame(t *testing.T) {
	built, options := releaseBuilt(t)
	if alone, taken := options(built), options(taking("")); !maps.Equal(alone, taken) {
		t.Errorf("alone %q, taken %q", alone, taken)
	}
}

// TestAProjectThatSwitchesOffWhatTheBuiltFileExemptsIsNotTheRelease: a rule the project switches off in an object of its
// own differs from the release's, for the very files the built file names and for more.
func TestAProjectThatSwitchesOffWhatTheBuiltFileExemptsIsNotTheRelease(t *testing.T) {
	built, options := releaseBuilt(t)
	alone := options(built)
	for rule, patterns := range map[string][]string{
		defaultExportRule: {configFiles, "**/*.config.*"},
		leakedRule:        {"**/*.test.*", "**/*.*"},
	} {
		for _, pattern := range patterns {
			own := ", { files: [\"" + pattern + "\"], rules: { \"" + rule + "\": \"off\" } }"
			if got := options(taking(own)); got[rule] == alone[rule] {
				t.Errorf("%s off in %s reads as the release: %q", rule, pattern, got[rule])
			}
		}
	}
}

// TestAChangedCopyOfTheBuiltTextIsNotTheRelease: a config that holds the built text with anything changed, added or
// taken out is the project's own.
func TestAChangedCopyOfTheBuiltTextIsNotTheRelease(t *testing.T) {
	built, options := releaseBuilt(t)
	alone := options(built)
	if !strings.Contains(built, `"**/*.test.*"`) {
		t.Fatalf("no pattern to widen in:\n%s", built)
	}
	if got := options(strings.Replace(built, `"**/*.test.*"`, `"**/*.*"`, 1)); got[leakedRule] == alone[leakedRule] {
		t.Errorf("a widened copy reads as the release: %q", got[leakedRule])
	}
	line := regexp.MustCompile(`(?m)^` + regexp.QuoteMeta(sumLine) + `[0-9a-f]{64}\n`).FindString(built)
	if line == "" {
		t.Fatalf("no sum line in:\n%s", built)
	}
	for name, text := range map[string]string{
		"code above it":     "globalThis.x = 1;\n" + built,
		"code below it":     built + "globalThis.x = 1;\n",
		"an object added":   strings.Replace(built, "\n];\n", ",\n  { files: [\"a/**\"], rules: {} }\n];\n", 1),
		"its sum taken out": strings.Replace(built, line, "", 1),
		"two sum lines":     strings.Replace(built, line, line+line, 1),
		"carriage returns":  strings.ReplaceAll(built, "\n", "\r\n"),
	} {
		if text == built {
			t.Fatalf("%s changes nothing", name)
		}
		if got := options(text); maps.Equal(got, alone) {
			t.Errorf("a copy with %s reads as the release: %q", name, got)
		}
	}
	if again, _ := releaseBuilt(t); again != built {
		t.Error("build writes other bytes for the same input")
	}
}
