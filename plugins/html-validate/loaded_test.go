package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestEveryConfigWrapped: a run walks what a project's config extends, so a JSON config is printed through the wrapper
// as a JavaScript one is.
func TestEveryConfigWrapped(t *testing.T) {
	for _, name := range []string{".htmlvalidate.json", ".htmlvalidate.mjs"} {
		got, err := HTMLValidate{}.Plan(wire.PlanRequest{Gathered: gathered(conf(name, rc)), For: wire.ForRun, Target: "source", Fixtures: []string{page}})
		if err != nil {
			t.Fatal(err)
		}
		place := got.Steps[0].Run.Place
		if root := place[0].Data.Text(); !strings.Contains(root, "./"+wrapperName) {
			t.Errorf("%s: the run extends %s", name, root)
		}
		var text string
		for _, f := range place {
			if f.Path == wrapperName {
				text = f.Data.Text()
			}
		}
		for _, want := range []string{"./" + name, "esmResolver", "resolveConfig", "cannot be loaded", "configPresets", "is no preset of html-validate", "is no list", "is not a text", "(it loads plugins)", "(it sets transform)"} {
			if !strings.Contains(text, want) {
				t.Errorf("%s: the wrapper lacks %q", name, want)
			}
		}
	}
}

// TestUnloaded: a package the wrapper cannot load is named, also where the print itself then fails.
func TestUnloaded(t *testing.T) {
	print := ran(1, "", unprintable+"extends.0 (no-such-package cannot be loaded)\nError: Failed to load\n")
	_, err := HTMLValidate{}.Plan(wire.PlanRequest{Gathered: gathered(conf(".htmlvalidate.json", rc), print), For: wire.ForRun, Target: "source", Round: 1, Fixtures: []string{page}})
	if err == nil || !strings.Contains(err.Error(), "no-such-package cannot be loaded") {
		t.Errorf("an unloadable package: %v", err)
	}
}
