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
	for _, f := range own(files...) {
		config = append(config, wire.Config{Path: f.Path, Data: &f.Data})
	}
	got, err := Vitest{}.Entries(wire.EntriesRequest{ToolVersion: "5.0.5", Config: config})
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

const atDefaults = `coverage.provider="v8" globals=false passWithNoTests=false`

func TestEntriesOfTheProjectsConfig(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"nothing named":  {"export default {}\n", atDefaults},
		"no test":        {"export default { name: 'a' }\n", atDefaults},
		"one named":      {wrap("globals: true,"), `coverage.provider="v8" globals=true passWithNoTests=false`},
		"a spread":       {wrap("...base,"), "unreadable: vitest.config.ts: line 4: a spread, a computed key or a member that is not read"},
		"a spread above": {"export default { ...base }\n", "unreadable: vitest.config.ts: line 1: a spread, a computed key or a member that is not read"},
		"test a name":    {"export default { test: shared }\n", "unreadable: vitest.config.ts: line 1: test is not an object literal"},
		"projects":       {wrap("projects: ['a'],"), "unreadable: vitest.config.ts: line 4: test.projects sets settings of its own, which are not read"},
		"workspace":      {wrap("workspace: ['a'],"), "unreadable: vitest.config.ts: line 4: test.workspace sets settings of its own, which are not read"},
		"a name":         {wrap("globals: on,"), "unreadable: vitest.config.ts: line 4: the value is not a plain literal"},
		"twice":          {wrap("globals: false,\n    globals: false,"), "unreadable: vitest.config.ts: line 5: globals stands twice"},
		"not split":      {"export default {\n", "unreadable: vitest.config.ts: line 1: a bracket that does not close"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, "vitest.config.ts", c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesTakeOneConfig(t *testing.T) {
	for name, c := range map[string]struct {
		files []string
		want  string
	}{
		"none":      {nil, "unreadable: there is no one Vitest config to read: 0 were given"},
		"vitest's":  {[]string{"vite.config.ts", "export default { test: { globals: true } }\n", "vitest.config.ts", "export default {}\n"}, atDefaults},
		"two":       {[]string{"a/vitest.config.ts", "export default {}\n", "b/vitest.config.ts", "export default {}\n"}, "unreadable: there is no one Vitest config to read: 2 were given"},
		"workspace": {[]string{"vitest.workspace.json", "[]"}, "unreadable: vitest.workspace.json: a workspace file sets settings of its own, which are not read"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, c.files...); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func TestEntriesOfTheBuiltFile(t *testing.T) {
	const notIt = "unreadable: vitest.yaml: not the file the plugin builds: "
	for name, c := range map[string]struct{ text, want string }{
		"as built":        {header + `{"test.coverage.provider":"v8","test.globals":true}` + "\n", `coverage.provider="v8" globals=true`},
		"nothing asked":   {header + "{}\n", ""},
		"no object":       {header + "null\n", notIt + "after its comment there is no JSON object"},
		"not json":        {header + "test: true\n", notIt + "after its comment there is no JSON object"},
		"another setting": {`{"test.name":"a"}`, notIt + `"test.name" is no setting of the plugin's`},
		"not under test":  {`{"globals":true}`, notIt + `"globals" is no setting of the plugin's`},
		"another kind":    {`{"test.globals":"yes"}`, notIt + "test.globals has a value of another kind"},
		"no provider":     {`{"test.coverage.provider":""}`, notIt + "test.coverage.provider has a value of another kind"},
	} {
		t.Run(name, func(t *testing.T) {
			if got := said(t, "vitest.yaml", c.text); got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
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
		"each is read":    {wire.ForConfig, 0, []string{"vitest.config.ts", "export default {}\n", "a/vite.config.ts", "const a = 1\n"}, "vitest.config.ts a/vite.config.ts"},
		"no config":       {wire.ForConfig, 0, nil, ""},
		"a built file":    {wire.ForConfig, 0, []string{"vitest.yaml", header + "{}\n"}, "vitest.yaml"},
		"no built file":   {wire.ForConfig, 0, []string{"vitest.yaml", "a: 1\n"}, "refused /config/0/data"},
		"not split":       {wire.ForConfig, 0, []string{"vitest.config.ts", "export default {}\n", "vite.config.ts", "'\n"}, "refused /config/1/data"},
		"an unsafe path":  {wire.ForConfig, 0, []string{"../vitest.config.ts", "export default {}\n"}, "refused /config/0/path"},
		"a later round":   {wire.ForConfig, 1, nil, "bug "},
		"a run of Vitest": {wire.ForRun, 0, nil, "unsupported "},
	} {
		t.Run(name, func(t *testing.T) {
			config := []wire.Config{}
			for _, f := range own(c.config...) {
				config = append(config, wire.Config{Path: f.Path, Data: &f.Data})
			}
			got, err := Vitest{}.Plan(wire.PlanRequest{ToolVersion: "5.0.5", Config: config, For: c.use, Round: c.round})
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
