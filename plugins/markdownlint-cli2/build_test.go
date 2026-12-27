package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// ask is what the plugin answers to op with body, its "ok" read into out; a refusal is returned as its text.
func ask(t *testing.T, op string, body map[string]any, out any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"contract": 4, "features": []string{}, "op": op, "body": body})
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]json.RawMessage
	raw := answer(t, b)
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("not JSON: %v: %s", err, raw)
	}
	ok, is := got["ok"]
	if !is {
		return string(raw)
	}
	if err := json.Unmarshal(ok, out); err != nil {
		t.Fatalf("%v: %s", err, raw)
	}
	return ""
}

func configFile(path, text string) map[string]any {
	return map[string]any{"path": path, "data": map[string]any{"text": text}}
}

func oneRule() []any {
	return []any{map[string]any{"folder": "", "tags": []string{}, "entries": []any{map[string]any{
		"key": "MD040", "target": "source", "trial": false, "rules": []string{"docs.a"}, "severity": "error", "files": []string{}, "exempt": []string{},
	}}}}
}

func buildBody(own ...any) map[string]any {
	return map[string]any{"tool_version": "0.24.0", "version_from": "installed", "inputs": []any{}, "places": map[string]any{},
		"packages": oneRule(), "own": own, "left_out": []any{}, "level": []any{}, "changed": []any{}, "shown": []any{}}
}

// TestTheLineGoesIntoTheConfigThatWins: a .markdownlint.* file replaces the config object of a .markdownlint-cli2.*
// file beside it, so an extends written into the latter would not be read.
func TestTheLineGoesIntoTheConfigThatWins(t *testing.T) {
	cli2 := configFile(".markdownlint-cli2.jsonc", `{"noBanner": true}`)
	for _, c := range []struct {
		name     string
		own      []any
		file, at string
	}{
		{"no config", []any{}, ".markdownlint.jsonc", "/extends"},
		{"both files", []any{cli2, configFile(".markdownlint.yaml", "MD010: true\n")}, ".markdownlint.yaml", "/extends"},
		{"the tool's own file alone", []any{cli2}, ".markdownlint-cli2.jsonc", "/config/extends"},
	} {
		t.Run(c.name, func(t *testing.T) {
			var got wire.BuildResponse
			if why := ask(t, "build", buildBody(c.own...), &got); why != "" {
				t.Fatal(why)
			}
			if len(got.Lines) != 1 || got.Lines[0].File != c.file || got.Lines[0].At != c.at || got.Lines[0].Target != builtPath {
				t.Fatalf("lines = %+v", got.Lines)
			}
		})
	}
}

// built is the file build writes for oneRule.
const built = "// mark\n{\"default\": false, \"MD040\": true}\n"

// readResult is what gragas hands back for the read step: the files it found.
func readResult(texts ...string) map[string]any {
	files := []any{}
	for _, text := range texts {
		files = append(files, configFile(builtPath, text))
	}
	return map[string]any{"round": 0, "step": 0, "kind": "read", "files": files}
}

var ran = map[string]any{"round": 0, "step": 1, "kind": "run", "exit": 0, "stdout": map[string]any{"text": ""}, "stderr": map[string]any{"text": ""}, "files": []any{}}

func taken(path, text string) map[string]any {
	return map[string]any{"tool_version": "0.24.0", "config": []any{configFile(path, text)}, "target": "source"}
}

// entriesOf is the entries of a project that took the line, by key; a refusal is returned as its text.
func entriesOf(t *testing.T, body map[string]any, have ...any) (map[string]wire.Entry, string) {
	t.Helper()
	body["have"] = have
	var got wire.EntriesResponse
	why := ask(t, "entries", body, &got)
	out := map[string]wire.Entry{}
	for _, e := range got.Entries {
		out[e.Key] = e
	}
	return out, why
}

var lines = []struct{ name, path, open, shut string }{
	{"a rules file", ".markdownlint.jsonc", `{"extends": "` + builtPath + `"`, `}`},
	{"the tool's own file", ".markdownlint-cli2.jsonc", `{"config": {"extends": "./` + builtPath + `"`, `}}`},
}

// TestAProjectThatTookTheLine: its config names the built file by extends, and gragas hands the plugin that config
// alone. The config's plan reads the built file, entries lays the project's config over it, and compare and build accept
// it. A run is refused: TestARunAsksForNoBuiltFile.
func TestAProjectThatTookTheLine(t *testing.T) {
	for _, c := range lines {
		t.Run(c.name, func(t *testing.T) {
			text := c.open + c.shut
			plan := taken(c.path, text)
			plan["for"], plan["round"], plan["have"] = "config", 0, []any{}
			var planned wire.PlanResponse
			if why := ask(t, "plan", plan, &planned); why != "" {
				t.Fatal(why)
			}
			if len(planned.Steps) != 2 || planned.Steps[0].Read == nil || planned.Steps[0].Read.Glob != builtPath || planned.Steps[1].Run == nil {
				t.Fatalf("steps = %+v", planned.Steps)
			}
			// The tool finds this config by its name and follows the extends itself, so the run names no file.
			if placed := planned.Steps[1].Run.Place[0].Data.Text(); strings.Contains(placed, "extends") {
				t.Fatalf("the plan places %s", placed)
			}

			got, why := entriesOf(t, taken(c.path, text), readResult(built), ran)
			if why != "" {
				t.Fatal(why)
			}
			if !got["MD040"].On || got["MD040"].Severity != wire.SeverityError || got["MD010"].On {
				t.Fatalf("MD040 = %+v, MD010 = %+v", got["MD040"], got["MD010"])
			}

			own := configFile(c.path, text)
			var answered wire.BuildResponse
			if why := ask(t, "build", buildBody(own), &answered); why != "" {
				t.Fatal(why)
			}
			if len(answered.Lines) != 1 || answered.Lines[0].File != c.path || len(answered.NotDone) != 0 {
				t.Fatalf("lines = %+v, not done = %+v", answered.Lines, answered.NotDone)
			}

			var compared wire.CompareResponse
			if why := ask(t, "compare", map[string]any{"tool_version": "0.24.0", "packages": oneRule(), "results": []any{},
				"built": []any{configFile(builtPath, answered.Files[0].Text)}, "own": []any{own}}, &compared); why != "" {
				t.Fatal(why)
			}
			if len(compared.Lines) != 0 || len(compared.Missing) != 0 || len(compared.Unread) != 0 {
				t.Fatalf("compare = %+v", compared)
			}
		})
	}
}

// TestARuleSwitchedBesideTheLine: what the project's config says is laid over the built file, so a rule it switches
// off or loosens there shows.
func TestARuleSwitchedBesideTheLine(t *testing.T) {
	for _, c := range lines {
		t.Run(c.name, func(t *testing.T) {
			got, why := entriesOf(t, taken(c.path, c.open+`, "MD040": false`+c.shut), readResult(built), ran)
			if why != "" || got["MD040"].On {
				t.Fatalf("off: %q, MD040 = %+v", why, got["MD040"])
			}
			got, why = entriesOf(t, taken(c.path, c.open+`, "MD040": "warning"`+c.shut), readResult(built), ran)
			if why != "" || got["MD040"].Severity != wire.SeverityWarning {
				t.Fatalf("loosened: %q, MD040 = %+v", why, got["MD040"])
			}
		})
	}
}

// TestTheBuiltFileThatCannotBeUsed: a built file that is not there, or that is not what the plugin reads, is refused
// by name.
func TestTheBuiltFileThatCannotBeUsed(t *testing.T) {
	text := lines[0].open + lines[0].shut
	for _, c := range []struct {
		name string
		read map[string]any
		says []string
	}{
		{"not there", readResult(), []string{builtPath, "add it to git"}},
		{"extends another", readResult(`{"extends": "base.json"}`), []string{builtPath, "itself extends another file"}},
		{"an unknown rule", readResult(`{"MD999": true}`), []string{"MD999"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, why := entriesOf(t, taken(lines[0].path, text), c.read, ran)
			for _, want := range c.says {
				if !strings.Contains(why, want) {
					t.Fatalf("answer %q does not say %q", why, want)
				}
			}
		})
	}
}

// TestAnotherFileThatIsNotGiven: only the built file is read; any other file a config extends is refused as before.
func TestAnotherFileThatIsNotGiven(t *testing.T) {
	plan := taken(".markdownlint.jsonc", `{"extends": ".gragas/presets/markdownlint-cli2/other.markdownlint.jsonc"}`)
	plan["for"], plan["round"], plan["have"] = "config", 0, []any{}
	var got wire.PlanResponse
	if why := ask(t, "plan", plan, &got); !strings.Contains(why, "does not hold that file") {
		t.Fatalf("answer %q", why)
	}
}

// TestARunAsksForNoBuiltFile: gragas hands a findings run no read, so its plan asks for none and refuses by name a
// config that extends the built file.
func TestARunAsksForNoBuiltFile(t *testing.T) {
	for _, c := range lines {
		t.Run(c.name, func(t *testing.T) {
			got, err := Markdownlint{}.Plan(wire.PlanRequest{
				Gathered: wire.Gathered{ToolVersion: "0.23.0", Config: []wire.Config{{Path: c.path, Data: &wire.Bytes{Data: []byte(c.open + c.shut)}}}},
				For:      wire.ForRun, Target: "source", Fixtures: []string{"a.md"},
			})
			if err == nil || !strings.Contains(err.Error(), builtPath) {
				t.Fatalf("plan = %+v, %v", got, err)
			}
		})
	}
}
