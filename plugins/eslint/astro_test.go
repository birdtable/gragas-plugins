package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func astroBuild(t *testing.T, key string, files ...string) wire.BuildResponse {
	t.Helper()
	resp, err := buildPlugin(t).Build(wire.BuildRequest{ToolVersion: "10.16.0", VersionFrom: wire.VersionManifest,
		Packages: []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{
			PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{"r"}},
			Files:       files, Exempt: []string{},
		}}}}})
	if err != nil {
		t.Fatal(err)
	}
	return resp
}

// TestAnEntryForAstroFilesIsWrittenForThem: the files of an entry for .astro are .astro files, read by their own
// parser, which the build asks for; a project with no such entry gets neither.
func TestAnEntryForAstroFilesIsWrittenForThem(t *testing.T) {
	requires := func(r wire.BuildResponse) bool {
		return slices.ContainsFunc(r.Requires, func(q wire.Requirement) bool { return q.Name == astroPackage })
	}
	built := astroBuild(t, "no-var", "**/*.astro")
	text := built.Files[0].Text
	for _, want := range []string{astroImport, astroObject, "[\"**/*.astro\", \"**/*.astro\"]"} {
		if !strings.Contains(text, want) {
			t.Errorf("the built file lacks %q:\n%s", want, text)
		}
	}
	if !requires(built) {
		t.Errorf("the parser is not asked for: %+v", built.Requires)
	}
	// both languages, where the entry names a glob of each
	both := astroBuild(t, "no-var", "**/*.astro", "src/**").Files[0].Text
	for _, want := range []string{"[\"src/**\", \"" + flatFiles + "\"]", "[\"**/*.astro\", \"**/*.astro\"]"} {
		if !strings.Contains(both, want) {
			t.Errorf("an entry for two globs lacks %q:\n%s", want, both)
		}
	}
	plain := astroBuild(t, "no-var", "src/**")
	if strings.Contains(plain.Files[0].Text, "astro") || requires(plain) {
		t.Errorf("an entry for no .astro file names astro:\n%s", plain.Files[0].Text)
	}
	typed := astroBuild(t, scopeMark+"typescript-eslint/no-floating-promises", "**/*.astro")
	if len(typed.NotDone) != 1 || typed.NotDone[0].What != astroTyped || strings.Contains(typed.Files[0].Text, "astro") || requires(typed) {
		t.Errorf("a typed rule for .astro files: not done %+v, requires %+v\n%s", typed.NotDone, typed.Requires, typed.Files[0].Text)
	}
}

// TestAnAstroFilesCommentsAreRead: ESLint reads them there as in the other files.
func TestAnAstroFilesCommentsAreRead(t *testing.T) {
	got, err := buildPlugin(t).Comments(wire.CommentsRequest{Files: []wire.File{{Path: "src/a.astro", Data: wire.Bytes{Data: []byte("---\n// eslint-disable-next-line no-var\nvar a = 1;\n---\n")}}}})
	if err != nil || len(got.Comments) != 1 {
		t.Fatalf("got %+v, %v", got.Comments, err)
	}
}

// TestAnEnableThatAstroDoesNotObeyEndsNoRange: ESLint reads no comment in an HTML comment or a style block of an
// .astro file, so the disable runs on. Risk: the range shown is shorter than what is off.
func TestAnEnableThatAstroDoesNotObeyEndsNoRange(t *testing.T) {
	const enable = "/* eslint-enable */\n"
	for name, between := range map[string]string{"an HTML comment": "<!--\n" + enable + "-->\n", "a style block": "<style>\n" + enable + "</style>\n"} {
		text := "---\n/* eslint-disable */\n---\n" + between + "<p />\n"
		for path, want := range map[string]int{"src/a.astro": strings.Count(text, "\n"), "src/a.ts": 5} {
			got := commentsOf(path, text)
			if len(got) != 1 || got[0].EndLine != want {
				t.Errorf("%s in %s: %+v, want the range to end on line %d", name, path, got, want)
			}
		}
	}
}
