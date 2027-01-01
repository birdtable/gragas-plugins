package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// readOut is a config read driven as gragas drives it: each read step is answered from files, with nothing for a name
// that is not there, and each print with rules. It is what was asked for, how many prints ran, and what Entries says.
func readOut(t *testing.T, config string, files map[string]string, rules string) (asked []string, prints int, err error) {
	t.Helper()
	p, made := New()
	if made != nil {
		t.Fatal(made)
	}
	of := []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(config)}}}
	var have []wire.Result
	final := false
	for round := 0; round < rounds && !final; round++ {
		plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: of, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
		if err != nil {
			return asked, prints, err
		}
		if len(plan.Steps) > stepsInARound {
			t.Fatalf("round %d holds %d steps", round, len(plan.Steps))
		}
		for _, s := range plan.Steps {
			if s.Read == nil {
				zero := 0
				prints++
				have = append(have, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}})
				continue
			}
			if strings.ContainsAny(s.Read.Glob, readSigns) && s.Read.Glob != builtRead {
				t.Errorf("a read step names %q, which holds a sign that reads more than it names", s.Read.Glob)
			}
			asked = append(asked, s.Read.Glob)
			got := wire.Result{Kind: wire.KindRead, Files: []wire.File{}}
			if text, ok := files[s.Read.Glob]; ok {
				got.Files = append(got.Files, wire.File{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(text)}})
			}
			have = append(have, got)
		}
		final = plan.Final
	}
	_, err = p.Entries(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: of, Have: have}, Target: "source"})
	return asked, prints, err
}

// TestAReadTakesInWhatTheConfigImports: each file by its exact path, what those import too, and a cycle ends.
func TestAReadTakesInWhatTheConfigImports(t *testing.T) {
	const rules = `{"no-var":[2]}`
	for _, c := range []struct {
		name, config string
		files        map[string]string
		asked        []string
	}{
		{"one file", `import team from "./team.config.js"; export default [...team];`,
			map[string]string{"team.config.js": `export default [];`}, []string{"team.config.js"}},
		{"one file further", `import x from "./conf/x.js"; export default x;`,
			map[string]string{"conf/x.js": `import y from "../y.js"; export default y;`, "y.js": `export default [];`},
			[]string{"conf/x.js", "y.js"}},
		{"two files that import each other", `import a from "./a.js"; export default a;`,
			map[string]string{"a.js": `import b from "./b.js"; export default b;`, "b.js": `import a from "./a.js"; export default [];`},
			[]string{"a.js", "b.js"}},
		{"a spread of a require", `module.exports = [...require("./a.cjs")];`,
			map[string]string{"a.cjs": `module.exports = [];`}, []string{"a.cjs"}},
		{"module.require", `module.exports = module.require("./a.cjs");`,
			map[string]string{"a.cjs": `module.exports = [];`}, []string{"a.cjs"}},
		{"named in a comment and in a text", "// import a from \"./a.js\";\nexport default [{ name: 'import \"./b.js\"' }];", nil, nil},
	} {
		asked, prints, err := readOut(t, c.config, c.files, rules)
		if err != nil || !slices.Equal(asked, c.asked) || prints != len(probes) {
			t.Errorf("%s: asked %q and printed %d, %v; want %q and %d", c.name, asked, prints, err, c.asked, len(probes))
		}
	}
}

// TestWhatAReadIsNotGivenRefusesTheConfig: a file that is not there for the read, one past the depth and one past the
// count each refuse the whole config, by name.
func TestWhatAReadIsNotGivenRefusesTheConfig(t *testing.T) {
	var many []string
	all := map[string]string{}
	for i := range mostImports + 1 {
		many = append(many, fmt.Sprintf(`import "./f%02d.js";`, i))
		all[fmt.Sprintf("f%02d.js", i)] = ""
	}
	for _, c := range []struct {
		name, config string
		files        map[string]string
		why          []string
	}{
		{"not tracked or a link", `import "./gone.js";`, nil, []string{"gone.js", "add it to git", "a link"}},
		{"too deep", `import "./a.js";`,
			map[string]string{"a.js": `import "./b.js";`, "b.js": `import "./c.js";`, "c.js": `import "./d.js";`, "d.js": ""},
			[]string{"d.js", "deeper than a read follows"}},
		{"too many", strings.Join(many, "\n"), all, []string{"f12.js", "more than 12 files"}},
		{"a spread of a require of no text", `module.exports = [...require(name)];`, nil, []string{"not one literal text"}},
		{"refused in an imported file", `import "./a.js";`, map[string]string{"a.js": `import "../b.js";`},
			[]string{"a.js", "../b.js", "leads out of the config's folder"}},
	} {
		_, _, err := readOut(t, c.config, c.files, `{}`)
		for _, why := range c.why {
			if err == nil || !strings.Contains(err.Error(), why) {
				t.Errorf("%s: %v, want a refusal with %q", c.name, err, why)
			}
		}
	}
}

// TestCompareJudgesAConfigThatImportsAFile: an off that an imported file sets is a weaker line, as one in the config is,
// and what that file names that no print follows is said as not looked at.
func TestCompareJudgesAConfigThatImportsAFile(t *testing.T) {
	const config = takesPreset + "team];\n"
	const text = "import team from \"./team.config.js\";\n" + config
	compared := func(team string) []string {
		built := builtOf(t, "", rootRule()...)
		results := func(rules string) []wire.Result {
			out := planned(t, builtPath, text, built, rules)
			// planned answers every read with the built file: the second is the imported one
			out[1].Files = []wire.File{{Path: "team.config.js", Data: wire.Bytes{Data: []byte(team)}}}
			return out
		}
		got, err := buildPlugin(t).Compare(wire.CompareRequest{
			ToolVersion:  "10.16.0",
			Packages:     rootRule(),
			Built:        []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
			Own:          []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(text)}}},
			Results:      results(`{"no-console":[0]}`),
			BuiltResults: planned(t, builtRead, built, built, `{"no-console":[2]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		var said []string
		for _, l := range got.Lines {
			said = append(said, l.Rule+" "+string(l.Verdict))
		}
		for _, u := range got.Unread {
			said = append(said, "unread "+u.Why)
		}
		for _, u := range got.Unseen {
			said = append(said, "unseen "+u.Why)
		}
		return said
	}
	if got := compared(`export default [{ rules: { "no-console": "off" } }];`); !slices.Equal(got, []string{"logs weaker"}) {
		t.Errorf("compare = %q, want the off of the imported file as a weaker line", got)
	}
	got := compared(`export default [other];`)
	if !slices.ContainsFunc(got, func(s string) bool { return strings.HasPrefix(s, "unseen the config holds other,") }) {
		t.Errorf("compare = %q, want what the imported file holds and is not followed", got)
	}
}

// TestTheFilesTakenInAreFollowedAsTheConfigIs: a default import, a require and a spread of one are followed into the
// file, and one that is not given whole, is changed or was not taken in is named.
func TestTheFilesTakenInAreFollowedAsTheConfigIs(t *testing.T) {
	of := func(path, text string) wire.Config {
		return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
	}
	for _, c := range []struct {
		name, config string
		files        []wire.Config
		found        []string
	}{
		{"default and spread", `import a from "./a.js"; export default [a, ...a];`,
			[]wire.Config{of("a.js", `export default [{ rules: {} }];`)}, []string{"a from ./a.js"}},
		{"spread once", `import a from "./a.js"; export default [...a];`, []wire.Config{of("a.js", `export default [];`)}, nil},
		{"require", `module.exports = [require("./a.js")];`, []wire.Config{of("a.js", `module.exports = [x()];`)}, []string{"x()"}},
		{"one further, from its own folder", `import x from "./conf/x.js"; export default x;`,
			[]wire.Config{of("conf/x.js", `import y from "../y.js"; export default [y];`), of("y.js", `export default z;`)}, []string{"z"}},
		{"a cycle", `import a from "./a.js"; export default a;`,
			[]wire.Config{of("a.js", `import b from "./b.js"; export default b;`), of("b.js", `import a from "./a.js"; export default a;`)}, nil},
		{"one name of a file", `import { a } from "./a.js"; export default [a];`,
			[]wire.Config{of("a.js", `export default [];`)}, []string{"a from ./a.js"}},
		{"not taken in", `import a from "./a.js"; export default a;`, nil, []string{"a from ./a.js"}},
		{"more done to a require", `const a = require("./a.js").concat(require("other")); module.exports = [...a];`,
			[]wire.Config{of("a.js", `module.exports = [];`)}, []string{"...a from ./a.js"}},
		{"a member of a require", "const a = require(\"./a.js\")\n  .strict;\nmodule.exports = a;",
			[]wire.Config{of("a.js", `module.exports = [];`)}, []string{"a from ./a.js"}},
		{"changed and then spread", `const a = require("./a.js"); a.push(require("other")); module.exports = [...a];`,
			[]wire.Config{of("a.js", `module.exports = [];`)}, []string{"...a from ./a.js"}},
		{"a spread of a require", `module.exports = [...require("./a.js")];`,
			[]wire.Config{of("a.js", `module.exports = [x()];`)}, []string{"x()"}},
		{"a file with a config's name", `import a from "./conf/eslint.config.base.js"; export default [...a];`,
			[]wire.Config{of("conf/eslint.config.base.js", `export default [{ files: ["src/**"] }];`)}, nil},
		{"a file with a config's name, not followed", `import { a } from "./conf/eslint.config.base.js"; export default [a];`,
			[]wire.Config{of("conf/eslint.config.base.js", `export default [x()];`)}, []string{"a from ./conf/eslint.config.base.js"}},
	} {
		found, _ := notFollowed([]wire.Config{of("eslint.config.mjs", c.config)}, c.files)
		want := slices.Clone(c.found)
		slices.Sort(want)
		if !slices.Equal(found, want) {
			t.Errorf("%s: not followed %q, want %q", c.name, found, want)
		}
	}
}

// TestABuiltLineWithMoreDoneToItIsNotThePlacedFile: a name stands for the placed file only where the statement ends
// after the require.
func TestABuiltLineWithMoreDoneToItIsNotThePlacedFile(t *testing.T) {
	for _, text := range []string{
		`const preset = require("` + builtTarget + `").concat(require("other")); module.exports = [...preset];`,
		`const preset = require("` + builtTarget + `"); preset.push(require("other")); module.exports = [...preset];`,
	} {
		found, _ := notFollowed([]wire.Config{{Path: "eslint.config.cjs", Data: &wire.Bytes{Data: []byte(text)}}}, nil)
		if want := []string{"...preset from " + builtTarget}; !slices.Equal(found, want) {
			t.Errorf("%s: not followed %q, want %q", text, found, want)
		}
	}
}

// TestAChainTakesARoundFromThePrints: the read says why it holds too few, and holds what it says.
func TestAChainTakesARoundFromThePrints(t *testing.T) {
	folders := func(n int) string {
		var out []string
		for i := range n {
			out = append(out, fmt.Sprintf(`"p%d/**"`, i))
		}
		return "export default [{ files: [" + strings.Join(out, ", ") + "] }];"
	}
	chain := map[string]string{"a.js": `import b from "./b.js"; export default b;`, "b.js": `export default [];`}
	config := "import a from \"./a.js\";\n" + folders(8)
	_, _, err := readOut(t, config, chain, `{"no-var":[2]}`)
	for _, why := range []string{"a read holds 16 then", "a chain of 2", "fewer folders"} {
		if err == nil || !strings.Contains(err.Error(), why) {
			t.Errorf("a chain of two: %v, want %q", err, why)
		}
	}
	chain["b.js"] = `import c from "./c.js"; export default c;`
	chain["c.js"] = `export default [{ files: ["q/**"] }];`
	_, prints, err := readOut(t, "import a from \"./a.js\";\n"+folders(2), chain, `{"no-var":[2]}`)
	if err != nil || prints > stepsInARound-1 {
		t.Errorf("a chain of three with a folder in its last file: %d prints, %v", prints, err)
	}
}

// TestAFolderAFileTakenInNamesIsTheConfigsOwn: ESLint reads every pattern from the config's folder, so one written in a
// file further down is no folder below that file.
func TestAFolderAFileTakenInNamesIsTheConfigsOwn(t *testing.T) {
	file := wire.Config{Path: "conf/x.js", Data: &wire.Bytes{Data: []byte(`export default [{ files: ["src/**"] }];`)}}
	if got := named(nil, []wire.Config{file}, "", nil); !slices.Equal(got, []string{"src"}) {
		t.Errorf("named = %q, want src", got)
	}
}

// TestWhatAPassedOverConfigImportsIsNotAskedFor: ESLint reads one config of a folder, and the read takes in its files.
func TestWhatAPassedOverConfigImportsIsNotAskedFor(t *testing.T) {
	of := func(path, text string) wire.Config {
		return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
	}
	in, err := sourcesOf([]wire.Config{of("eslint.config.js", `import "./a.js";`), of("eslint.config.mjs", `import "./b.js";`)}, nil)
	if err != nil || !slices.Equal(in.asks, []string{"a.js"}) {
		t.Errorf("asks = %q, %v; want a.js alone", in.asks, err)
	}
}

// TestEveryReadOfEveryRecordedPlanIsAFileTheCodeNames. The manifest lets a plan ask for any tracked file, so the plugin
// alone holds itself to these: the built file, and the paths imported finds in the config and in the files read so far,
// none with a sign that reads more than it names.
func TestEveryReadOfEveryRecordedPlanIsAFileTheCodeNames(t *testing.T) {
	p, made := New()
	if made != nil {
		t.Fatal(made)
	}
	requests, err := filepath.Glob("5.2.0/testdata/cases/*/request.json")
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, path := range requests {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var request struct {
			Op   string
			Body json.RawMessage
		}
		if err := json.Unmarshal(data, &request); err != nil {
			t.Fatal(err)
		}
		if request.Op != "plan" {
			continue
		}
		var req wire.PlanRequest
		if err := json.Unmarshal(request.Body, &req); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		plan, err := p.Plan(req)
		if err != nil {
			continue // a refused plan asks for nothing
		}
		named := []string{builtRead}
		add := func(from, code string) {
			found, _ := imported(from, code)
			named = append(named, found...)
		}
		for _, f := range req.Config {
			if f.Data != nil {
				add("", f.Data.Text())
			}
		}
		for _, r := range req.Have {
			if r.Kind == wire.KindRead {
				for _, f := range r.Files {
					add(f.Path, string(f.Data.Data))
				}
			}
		}
		for _, s := range plan.Steps {
			if s.Read == nil {
				continue
			}
			read++
			if !slices.Contains(named, s.Read.Glob) || s.Read.Glob != builtRead && strings.ContainsAny(s.Read.Glob, readSigns) {
				t.Errorf("%s: a read step names %q, which is not a file the code names", path, s.Read.Glob)
			}
		}
	}
	if read == 0 {
		t.Fatal("no recorded plan holds a read step")
	}
}
