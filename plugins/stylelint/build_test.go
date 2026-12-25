package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestBuild(t *testing.T) {
	entry := func(key, rule, value string) packageEntry {
		e := packageEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Rules: []string{rule}}}
		if value != "" {
			e.Value = json.RawMessage(value)
		}
		return e
	}
	got, err := Stylelint{}.build(buildRequest{
		Mark:     "built",
		Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{entry("color-no-hex", "colors", ""), entry("max-nesting-depth", "depth", "2")}}},
		LeftOut:  []decision{{Rule: "colors", Folders: []string{"apps/web/legacy"}}},
		Changed:  []changedValue{{Rule: "depth", Key: "max-nesting-depth", Target: "source", Value: json.RawMessage("3")}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "apps/web/stylelint.config.mjs" {
		t.Fatalf("files: %+v", got.Files)
	}
	body, ok := strings.CutPrefix(got.Files[0].Text, "// built\nexport default ")
	if !ok {
		t.Fatalf("head: %s", got.Files[0].Text)
	}
	var config map[string]any
	if err := json.Unmarshal([]byte(strings.TrimSuffix(body, ";\n")), &config); err != nil {
		t.Fatal(err)
	}
	const want = `{"overrides":[{"files":["legacy/**"],"rules":{"color-no-hex":null}}],"rules":{"color-no-hex":[true],"max-nesting-depth":[3]}}`
	if b, _ := json.Marshal(config); string(b) != want {
		t.Errorf("config: %s", b)
	}
	if len(got.Lines) != 1 || got.Lines[0].Target != "../../.gragas/presets/stylelint/apps/web/stylelint.config.mjs" || got.Lines[0].File != "apps/web/.stylelintrc.json" {
		t.Errorf("lines: %+v", got.Lines)
	}
}
