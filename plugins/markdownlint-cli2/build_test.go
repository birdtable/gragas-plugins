package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const builtPath = ".gragas/presets/markdownlint-cli2/shared.markdownlint.jsonc"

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

// TestAProjectThatTookTheLine: its config names the built file by extends, and gragas hands the plugin that config
// alone. plan, for the config and for a run, compare and build accept it. entries cannot list what it was not given.
func TestAProjectThatTookTheLine(t *testing.T) {
	for _, c := range []struct{ name, path, text string }{
		{"a rules file", ".markdownlint.jsonc", `{"extends": "` + builtPath + `"}`},
		{"the tool's own file", ".markdownlint-cli2.jsonc", `{"config": {"extends": "./` + builtPath + `"}}`},
	} {
		t.Run(c.name, func(t *testing.T) {
			own := configFile(c.path, c.text)
			plan := map[string]any{"tool_version": "0.24.0", "config": []any{own}, "have": []any{}, "target": "source", "round": 0}
			for _, f := range []string{"config", "run"} {
				plan["for"] = f
				delete(plan, "fixtures")
				if f == "run" {
					plan["fixtures"] = []string{"a.md"}
				}
				var got wire.PlanResponse
				if why := ask(t, "plan", plan, &got); why != "" {
					t.Fatalf("plan for %s: %s", f, why)
				}
				// The tool finds this config by its name and follows the extends itself, so the run names no file.
				if text := got.Steps[0].Run.Place[0].Data.Text(); strings.Contains(text, "extends") {
					t.Fatalf("plan for %s places %s", f, text)
				}
			}

			var built wire.BuildResponse
			if why := ask(t, "build", buildBody(own), &built); why != "" {
				t.Fatal(why)
			}
			if len(built.Lines) != 1 || built.Lines[0].File != c.path || len(built.NotDone) != 0 {
				t.Fatalf("lines = %+v, not done = %+v", built.Lines, built.NotDone)
			}

			var compared wire.CompareResponse
			if why := ask(t, "compare", map[string]any{"tool_version": "0.24.0", "packages": oneRule(), "results": []any{},
				"built": []any{configFile(builtPath, built.Files[0].Text)}, "own": []any{own}}, &compared); why != "" {
				t.Fatal(why)
			}
			if len(compared.Lines) != 0 || len(compared.Missing) != 0 || len(compared.Unread) != 0 {
				t.Fatalf("compare = %+v", compared)
			}

			var entries wire.EntriesResponse
			if why := ask(t, "entries", map[string]any{"tool_version": "0.24.0", "config": []any{own}, "have": []any{}, "target": "source"}, &entries); !strings.Contains(why, "does not hold that file") {
				t.Fatalf("entries: %q", why)
			}
		})
	}
}
