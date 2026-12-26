package main

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// spaceless is a built file without its layout, to look for one of its members.
func spaceless(s string) string { return strings.Join(strings.Fields(s), "") }

// TestProjectDecisions is build and compare on what a project decided, of a repository with a package below its root.
func TestProjectDecisions(t *testing.T) {
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	entry := func(key string, options string, rules ...string) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: "error", Rules: rules}}
		if options != "" {
			e.Options = wire.Value(options)
		}
		return e
	}
	packages := []wire.BuildPackage{{Folder: "services/api", Entries: []wire.BuildEntry{
		entry("errcheck", "", "errors", "resources"),
		entry("lll", `{"line-length":120}`, "lines"),
		entry("unused", "", "dead"),
	}}}
	req := wire.BuildRequest{
		ToolVersion: "2.15.0",
		Inputs:      []wire.File{{Path: settingsInput, Data: wire.Bytes{Data: []byte("{}\n")}}},
		Packages:    packages,
		LeftOut:     []wire.RuleLeftOut{{Rule: "errors"}, {Rule: "dead"}, {Rule: "lines", Folders: []string{"services/api/gen"}}},
	}
	built, err := p.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	text := built.Files[0].Text
	for _, want := range []string{
		`"errcheck"`,              // two rules share it and one is left out
		`"disable":["unused"]`,    // a standard linter runs unless it is disabled
		`(?:services/api/.*)`,     // the linters are held to the package's folder
		`(?:services/api/gen/.*)`, // the folder the project left out
		`"path-except":`, `"path":`,
		`"relative-path-mode":"cfg"`, // the paths hold when the linter starts in a module below the root
	} {
		if !strings.Contains(spaceless(text), want) {
			t.Errorf("the built file lacks %s:\n%s", want, text)
		}
	}
	if len(built.NotDone) != 1 || built.NotDone[0].Rule != "errors" {
		t.Errorf("not_done = %+v, want errors alone", built.NotDone)
	}

	// The project's own word on a linter stays, and the file never names it in both lists.
	req.Own = []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte("linters:\n  disable: [lll]\n  enable: [unused]\n")}}}
	flipped, err := p.Build(req)
	if err != nil {
		t.Fatalf("build with the project's own lists: %v", err)
	}
	both := spaceless(flipped.Files[0].Text)
	if !strings.Contains(both, `"disable":["lll"]`) || !strings.Contains(both, `"enable":["errcheck","unused"]`) {
		t.Errorf("the lists are not the project's:\n%s", flipped.Files[0].Text)
	}

	own := "linters:\n  settings:\n    lll:\n      line-length: 160\n"
	stricterOwn := "linters:\n  settings:\n    lll:\n      line-length: 100\n"
	for _, c := range []struct {
		own     string
		verdict wire.Verdict
		looser  bool
	}{
		{own, wire.VerdictWeaker, true},
		{stricterOwn, wire.VerdictStricter, false},
	} {
		file := wire.File{Path: "project.yml", Data: wire.Bytes{Data: []byte(c.own)}}
		req.Own = []wire.File{file}
		after, err := p.Build(req)
		if err != nil {
			t.Fatalf("build with the project's own value: %v", err)
		}
		// The built file as gragas has it, with the project's line in it.
		// gragas asks of the entries that still have a rule: unused was left out everywhere.
		got, err := p.Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Folder: "services/api", Entries: packages[0].Entries[:2]}},
			Built:    []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(after.Files[0].Text)}}},
			Own:      []wire.File{file},
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+string(l.Verdict)+" "+strconv.FormatBool(l.Looser != nil && *l.Looser)+" "+strconv.Itoa(l.Line))
		}
		// The built file runs every linter with the entry's value or the project's.
		if len(got.Missing) != 0 {
			t.Errorf("missing = %+v, want none", got.Missing)
		}
		if want := "lines " + string(c.verdict) + " " + strconv.FormatBool(c.looser) + " 4"; !slices.Equal(said, []string{want}) {
			t.Errorf("compare = %q, want %q; unread %+v", said, want, got.Unread)
		}
		if !strings.Contains(after.Files[0].Text, "line-length") {
			t.Errorf("the built file lost the setting:\n%s", after.Files[0].Text)
		}
	}

	// The same thing said twice: the first keeps its verdict and only the second is twice. Two values of one setting
	// keep their own, so a weaker one never stands behind a twice.
	for _, c := range []struct {
		own  string
		want []string
	}{
		{"linters:\n  enable: [errcheck, errcheck]\n", []string{"errors covered", "resources covered", "errors twice", "resources twice"}},
		{"linters:\n  settings:\n    lll:\n      line-length: 160\n      Line-Length: 100\n", []string{"lines weaker", "lines stricter"}},
		// A value that cannot be compared is unread, never covered.
		{"linters:\n  settings:\n    lll:\n      line-length: wide\n", nil},
	} {
		got, err := p.Compare(wire.CompareRequest{
			Packages: packages,
			Built:    []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(text)}}},
			Own:      []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(c.own)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+string(l.Verdict))
		}
		if !slices.Equal(said, c.want) {
			t.Errorf("compare = %q, want %q; unread %+v", said, c.want, got.Unread)
		}
	}

	compared := func(of []wire.BuildPackage, built, own string) (said []string, got wire.CompareResponse) {
		t.Helper()
		got, err := p.Compare(wire.CompareRequest{
			Packages: of,
			Built:    []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(built)}}},
			Own:      []wire.File{{Path: "project.yml", Data: wire.Bytes{Data: []byte(own)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+string(l.Verdict))
		}
		return said, got
	}
	// A setting the built file lacks, or holds at a value that is neither side's, is missing.
	for _, built := range []string{
		`{"linters":{"enable":["errcheck","lll","unused"]}}`,
		`{"linters":{"enable":["errcheck","lll","unused"],"settings":{"lll":{"line-length":999}}}}`,
		`{"linters":{"enable":["errcheck","unused"],"settings":{"lll":{"line-length":120}}}}`,
	} {
		if _, got := compared(packages, built, "linters:\n  settings:\n    lll:\n      line-length: 160\n"); len(got.Missing) != 1 || got.Missing[0].Rule != "lines" {
			t.Errorf("%s: missing = %+v, want lines alone", built, got.Missing)
		}
	}
	for _, c := range []struct {
		own    string
		want   []string
		unread int
	}{
		{"linters:\n  disable: [lll]\n", []string{"lines weaker"}, 0},
		{"linters:\n  settings:\n    errcheck:\n      exclude-functions: [os.Remove]\n", nil, 1},
		{"issues:\n  max-same-issues: 3\n", []string{" weaker"}, 0},
		{"linters:\n  exclusions:\n    generated: lax\n", []string{" weaker"}, 0},
		{"severity:\n  rules:\n    - linters: [lll]\n      severity: error\n", []string{"lines covered"}, 0},
	} {
		said, got := compared(packages, text, c.own)
		if !slices.Equal(said, c.want) || len(got.Unread) != c.unread {
			t.Errorf("%q: compare = %q with %d unread, want %q with %d: %+v", c.own, said, len(got.Unread), c.want, c.unread, got.Unread)
		}
	}
	// An untouched project has nothing that is not judged.
	if said, got := compared([]wire.BuildPackage{{Folder: "services/api", Entries: packages[0].Entries[:2]}}, text, "version: \"2\"\n"); len(said) != 0 || len(got.Missing) != 0 || len(got.Unread) != 0 {
		t.Errorf("an untouched project: %q %+v", said, got)
	}
	// The same weaker line in a second module's file is in force there too.
	twice, err := p.Compare(wire.CompareRequest{Packages: packages,
		Built: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(text)}}},
		Own: []wire.File{
			{Path: "a/project.yml", Data: wire.Bytes{Data: []byte("linters:\n  disable: [lll]\n")}},
			{Path: "b/project.yml", Data: wire.Bytes{Data: []byte("linters:\n  disable: [lll]\n")}},
		}})
	if err != nil {
		t.Fatal(err)
	}
	if len(twice.Lines) != 2 || twice.Lines[1].Verdict != wire.VerdictWeaker {
		t.Errorf("two files: %+v", twice.Lines)
	}

	// Two entries of one linter in one package, one at warning: the row would take the error one's findings too.
	warn := entry("lll", "", "soft")
	warn.Severity, warn.Files = "warning", []string{"**/*_gen.go"}
	hard := entry("lll", "", "lines")
	hard.Files = []string{"**/*.go"}
	two, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Inputs: req.Inputs, Packages: []wire.BuildPackage{{Folder: "services/api", Entries: []wire.BuildEntry{hard, warn}}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(spaceless(two.Files[0].Text), `"severity":"warning"`) || len(two.NotDone) != 1 || two.NotDone[0].What != "level-warn" {
		t.Errorf("a warning row over an error's files: %+v\n%s", two.NotDone, two.Files[0].Text)
	}

	// The second package's stricter value wins, and not_done names each rule in its own folder.
	joined, err := p.Build(wire.BuildRequest{ToolVersion: "2.15.0", Inputs: req.Inputs, Packages: []wire.BuildPackage{
		{Folder: "a", Entries: []wire.BuildEntry{entry("lll", `{"line-length":120}`, "loose")}},
		{Folder: "b", Entries: []wire.BuildEntry{entry("lll", `{"line-length":100}`, "tight")}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var named []string
	for _, n := range joined.NotDone {
		named = append(named, n.Rule+" "+strings.Join(n.Folders, ","))
	}
	if !slices.Equal(named, []string{"loose a", "tight b"}) {
		t.Errorf("not_done = %q", named)
	}
	if !strings.Contains(spaceless(joined.Files[0].Text), `"line-length":100`) {
		t.Errorf("the stricter value is not the one written:\n%s", joined.Files[0].Text)
	}

	// A glob at any depth whose first name is the package's own folder's holds the whole package.
	for _, c := range []struct{ glob, path string }{
		{"**/internal/**", "services/internal/api/a.go"},
		{"**/internal/api/*.go", "services/internal/api/a.go"},
		{"**/internal/**", "services/internal/api/deep/a.go"},
	} {
		re, ok := within(c.glob, "services/internal/api")
		if !ok || !regexp.MustCompile(anyOf([]string{re})).MatchString(c.path) {
			t.Errorf("%s does not hold %s: %q %v", c.glob, c.path, re, ok)
		}
	}

	// The paths are counted from the folder the file stands in.
	for at, want := range map[string]string{
		".gragas/presets/golangci-lint": `^(?:\.\./\.\./\.\./services/api/.*)$`,
		"services":                      `^(?:api/.*)$`,
		"services/api":                  `^(?:(?:[^.]|\.[^.]).*)$`,
		"services/web":                  `^(?:\.\./api/.*)$`,
	} {
		if got := anyOf(counted(at, []string{folderRegexp("services/api")})); got != want {
			t.Errorf("from %s: %s, want %s", at, got, want)
		}
	}

	// A run takes the built file's path mode.
	if err := judgeRunConfigs(wire.Gathered{Config: []wire.Config{cfg(mergeFile, text)}}); err != nil {
		t.Errorf("the run refuses the built file: %v", err)
	}
}
