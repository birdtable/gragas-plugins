package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestBuild(t *testing.T) {
	entry := func(key, rule string) packageEntry {
		return packageEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Rules: []string{rule}}}
	}
	got, err := HTMLValidate{}.build(buildRequest{
		Packages: []packageEntries{{Folder: "apps/web", Entries: []packageEntry{entry("void-style", "voids"), entry("no-inline-style", "styles")}}},
		LeftOut:  []decision{{Rule: "voids"}, {Rule: "styles", Folders: []string{"apps/web/mail"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Files) != 1 || got.Files[0].Path != "apps/web/.htmlvalidate.mjs" {
		t.Fatalf("files: %+v", got.Files)
	}
	text := got.Files[0].Text
	if strings.Contains(text, "void-style") || strings.Contains(text, "root") || !strings.Contains(text, `"no-inline-style": "error"`) {
		t.Errorf("text: %s", text)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].Rule != "styles" || got.NotDone[0].What != "leave-out-folder" {
		t.Errorf("not done: %+v", got.NotDone)
	}
	if len(got.Lines) != 1 || got.Lines[0].Target != "../../.gragas/presets/html-validate/apps/web/.htmlvalidate.mjs" {
		t.Errorf("lines: %+v", got.Lines)
	}
}
