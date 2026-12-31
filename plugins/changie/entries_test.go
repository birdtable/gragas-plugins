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
	got, err := Changie{}.Entries(wire.EntriesRequest{ToolVersion: "1.26.0", Config: config})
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
		"the folder":     {"unreleasedDir: unreleased\n", `unreleasedDir="unreleased"`},
		"one spelling":   {"unreleasedDir: ./unreleased/\n", `unreleasedDir="unreleased"`},
		"none named":     {"changesDir: .changes\n", `unreleasedDir=""`},
		"the wrong type": {"unreleasedDir: [a]\n", "unreadable: .changie.yaml: line 1: cannot unmarshal !!seq into string"},
		"does not parse": {"kinds: [", "unreadable: .changie.yaml: yaml: line 1: did not find expected node content"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, ".changie.yaml", c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesOfTheBuiltFile(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"as built":      {header + `{"unreleasedDir":"unreleased"}` + "\n", `unreleasedDir="unreleased"`},
		"nothing asked": {header + "{}\n", ""},
		"no object":     {header + "null\n", "unreadable: changie.yaml: not the file the plugin builds: after its comment there is no JSON object"},
		"another key":   {`{"changesDir":"a"}`, `unreadable: changie.yaml: not the file the plugin builds: "changesDir" is no folder of unreleasedDir`},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, builtName, c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesTakeOneConfig(t *testing.T) {
	want := "unreadable: there is no one changie config to read: 2 were given"
	if got := said(t, ".changie.yaml", "a: 1\n", ".changie.yml", "a: 1\n"); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestAnEntryWithNoValueIsNeverHeld: a binding with no value is not done, and no comparison speaks for its rule.
func TestAnEntryWithNoValueIsNeverHeld(t *testing.T) {
	built, err := Changie{}.Build(wire.BuildRequest{Packages: packages("")})
	if err != nil {
		t.Fatal(err)
	}
	compared, err := Changie{}.Compare(wire.CompareRequest{Packages: packages(""), Own: own("unreleasedDir: next\n")})
	if err != nil {
		t.Fatal(err)
	}
	if len(built.NotDone) != 1 || built.NotDone[0].What != "value" || len(compared.Lines)+len(compared.Missing) != 0 {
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
		"each is read":   {wire.ForConfig, 0, []string{".changie.yaml", "unreleasedDir: unreleased\n", "a/.changie.yaml", "unreleasedDir: unreleased\n"}, ".changie.yaml a/.changie.yaml"},
		"no config":      {wire.ForConfig, 0, nil, ""},
		"a built file":   {wire.ForConfig, 0, []string{builtName, header + "{}\n"}, ""},
		"no built file":  {wire.ForConfig, 0, []string{builtName, "a: 1\n"}, "refused /config/0/data"},
		"does not read":  {wire.ForConfig, 0, []string{".changie.yaml", "unreleasedDir: unreleased\n", "a/.changie.yaml", "kinds: ["}, "refused /config/1/data"},
		"an unsafe path": {wire.ForConfig, 0, []string{"../.changie.yaml", "unreleasedDir: unreleased\n"}, "refused /config/0/path"},
		"a later round":  {wire.ForConfig, 1, nil, "bug "},
		"a run":          {wire.ForRun, 0, nil, "unsupported "},
	} {
		t.Run(name, func(t *testing.T) {
			config := []wire.Config{}
			for i := 0; i < len(c.config); i += 2 {
				config = append(config, wire.Config{Path: c.config[i], Data: &wire.Bytes{Data: []byte(c.config[i+1])}})
			}
			got, err := Changie{}.Plan(wire.PlanRequest{ToolVersion: "1.26.0", Config: config, For: c.use, Round: c.round})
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
