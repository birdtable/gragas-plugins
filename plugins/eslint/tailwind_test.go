package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestABuildRefusesATailwindRuleWithNoStylesheet: a rule that names no stylesheet is refused, and each path it names is
// written from the root. Risk: a build passes whose rules judge by Tailwind's default theme.
func TestABuildRefusesATailwindRuleWithNoStylesheet(t *testing.T) {
	entry := func(options string) []wire.PresetEntry {
		return []wire.PresetEntry{{Key: "better-tailwindcss/no-unknown-classes", Target: "source", Severity: wire.SeverityError, Rules: []string{"classes"}, Options: wire.Value(options)}}
	}
	for _, options := range []string{``, `{}`, `{"entryPoint":""}`, `{"entryPoint":1}`} {
		if _, err := buildFrom(t, entry(options)); err == nil || !strings.Contains(err.Error(), "names no entryPoint") {
			t.Errorf("options %q: %v", options, err)
		}
	}
	built, err := buildFrom(t, entry(`{"cwd":"apps/web","entryPoint":"apps/web/app.css","tsconfig":"/abs/tsconfig.json"}`))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`stylesheet(import.meta.dirname + "/../../../apps/web/app.css")`,
		`import.meta.dirname + "/../../../apps/web"`,
		`"/abs/tsconfig.json"`,
		`const stylesheet = (path) =>`,
		`import { statSync } from "node:fs";`,
	} {
		if !strings.Contains(built.Files[0].Text, want) {
			t.Errorf("the built file does not hold %s:\n%s", want, built.Files[0].Text)
		}
	}
	built, err = buildFrom(t, entry(`{"entryPoint":"/abs/app.css"}`))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(built.Files[0].Text, `"entryPoint": stylesheet("/abs/app.css")`) {
		t.Errorf("an absolute stylesheet is not checked:\n%s", built.Files[0].Text)
	}
}
