package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// said is the entries of files given as config, each "key=value", or what the plugin said instead.
func said(t *testing.T, files ...string) string {
	t.Helper()
	config := []wire.Config{}
	for i := 0; i < len(files); i += 2 {
		config = append(config, wire.Config{Path: files[i], Data: &wire.Bytes{Data: []byte(files[i+1])}})
	}
	got, err := Goreleaser{}.Entries(wire.EntriesRequest{ToolVersion: "2.0.0", Config: config})
	var fault *wire.Error
	switch {
	case errors.As(err, &fault) && fault.Code == wire.CodeUnreadable:
		return "unreadable: " + fault.Message
	case err != nil:
		t.Fatal(err)
	}
	out := []string{}
	for _, e := range got.Entries {
		out = append(out, fmt.Sprintf("%s=%s", e.Key, e.Value))
	}
	return strings.Join(out, " ")
}

func TestEntriesOfTheProjectsConfig(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"both held":           {"archives:\n  - files: [LICENSE, NOTICE]\n", archivesKey + `=["LICENSE","NOTICE"] ` + changelogKey + "=false"},
		"nothing named":       {"builds: []\n", archivesKey + `=["LICENSE"] ` + changelogKey + "=false"},
		"one lacks one":       {"archives:\n  - files: [LICENSE, NOTICE]\n  - files: [NOTICE]\nchangelog:\n  disable: true\n", archivesKey + `=["NOTICE"] ` + changelogKey + "=true"},
		"a string":            {"archives:\n  - files: [LICENSE, NOTICE]\nchangelog:\n  disable: 'True'\n", archivesKey + `=["LICENSE","NOTICE"] ` + changelogKey + "=true"},
		"a binary for one os": {"archives:\n  - files: [LICENSE, NOTICE]\n    format_overrides:\n      - goos: windows\n        formats: [binary]\n", archivesKey + `=[] ` + changelogKey + "=false"},
		"a template":          {"changelog:\n  disable: '{{ .Env.X }}'\n", "unreadable: .goreleaser.yaml: changelog.disable is a template, which can answer either way"},
		"another kind":        {"changelog:\n  disable: 1\n", "unreadable: .goreleaser.yaml: changelog.disable is neither true or false nor text"},
		"includes":            {"includes:\n  - from_file:\n      path: ./more.yaml\n", "unreadable: .goreleaser.yaml: it includes other files, which this plugin does not read, so what GoReleaser makes of it is not told"},
		"the wrong type":      {"archives: foo\n", "unreadable: .goreleaser.yaml: line 1: cannot unmarshal !!str `foo` into []main.archive"},
		"a pattern":           {"archives:\n  - files: ['**/*']\n", `unreadable: .goreleaser.yaml: this plugin does not read the pattern "**/*", so whether every archive holds LICENSE is not told`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, ".goreleaser.yaml", c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesOfTheBuiltFile(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"as built":      {header + `{"archives":["LICENSE","NOTICE"],"` + changelogKey + `":false}` + "\n", archivesKey + `=["LICENSE","NOTICE"] ` + changelogKey + "=false"},
		"nothing asked": {header + "{}\n", ""},
		"no object":     {header + "null\n", "unreadable: goreleaser-reference.yaml: not the file the plugin builds: after its comment there is no JSON object"},
		"another value": {`{"archives":["LICENSE"]}`, "unreadable: goreleaser-reference.yaml: not the file the plugin builds: archives has another value"},
		"another kind":  {`{"` + changelogKey + `":"no"}`, "unreadable: goreleaser-reference.yaml: not the file the plugin builds: " + changelogKey + " is neither true nor false"},
		"another key":   {`{"builds":[]}`, `unreadable: goreleaser-reference.yaml: not the file the plugin builds: "builds" is no key of the plugin's`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, builtName, c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesTakeOneConfig(t *testing.T) {
	want := "unreadable: there is no one GoReleaser config to read: 2 were given"
	if got := said(t, ".goreleaser.yaml", "a: 1\n", ".goreleaser.yml", "a: 1\n"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAnEntryWithNoValueIsNeverHeld: a binding with no value is not done, and no comparison speaks for its rule.
func TestAnEntryWithNoValueIsNeverHeld(t *testing.T) {
	blank := map[string]string{archivesKey: "", changelogKey: ""}
	built, err := Goreleaser{}.Build(wire.BuildRequest{Packages: packages(blank)})
	if err != nil {
		t.Fatal(err)
	}
	compared, err := Goreleaser{}.Compare(wire.CompareRequest{Packages: packages(blank), Own: own("changelog:\n  disable: true\n")})
	if err != nil {
		t.Fatal(err)
	}
	if len(built.NotDone) != 2 || built.NotDone[0].What != "value" || len(compared.Lines)+len(compared.Missing) != 0 {
		t.Fatalf("%+v %+v", built.NotDone, compared)
	}
}

// TestPlan: each row's want is the read globs, or the fault's code and path.
func TestPlan(t *testing.T) {
	for name, c := range map[string]struct {
		use    wire.For
		round  int
		config []string
		want   string
	}{
		"each is read":   {wire.ForConfig, 0, []string{".goreleaser.yaml", "builds: []\n", "a/.goreleaser.yaml", "builds: []\n"}, ".goreleaser.yaml a/.goreleaser.yaml"},
		"no config":      {wire.ForConfig, 0, nil, ""},
		"a built file":   {wire.ForConfig, 0, []string{builtName, header + "{}\n"}, ""},
		"no built file":  {wire.ForConfig, 0, []string{builtName, "a: 1\n"}, "refused /config/0/data"},
		"does not read":  {wire.ForConfig, 0, []string{".goreleaser.yaml", "builds: []\n", "a/.goreleaser.yaml", "archives: {"}, "refused /config/1/data"},
		"an unsafe path": {wire.ForConfig, 0, []string{"../.goreleaser.yaml", "builds: []\n"}, "refused /config/0/path"},
		"a later round":  {wire.ForConfig, 1, nil, "bug "},
		"a run":          {wire.ForRun, 0, nil, "unsupported "},
	} {
		t.Run(name, func(t *testing.T) {
			config := []wire.Config{}
			for i := 0; i < len(c.config); i += 2 {
				config = append(config, wire.Config{Path: c.config[i], Data: &wire.Bytes{Data: []byte(c.config[i+1])}})
			}
			got, err := Goreleaser{}.Plan(wire.PlanRequest{ToolVersion: "2.0.0", Config: config, For: c.use, Round: c.round})
			var fault *wire.Error
			words := []string{}
			if errors.As(err, &fault) {
				words = []string{string(fault.Code), fault.Path}
			} else if err != nil {
				t.Fatal(err)
			} else if !got.Final {
				t.Error("not final")
			}
			for _, s := range got.Steps {
				words = append(words, s.Read.Glob)
			}
			if said := strings.Join(words, " "); said != c.want {
				t.Errorf("got %q, want %q", said, c.want)
			}
		})
	}
}
