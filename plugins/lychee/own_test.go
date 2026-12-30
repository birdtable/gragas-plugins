package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
)

const ownFile = ".gragas/presets/lychee/" + ownName

// one is the request's packages: the root alone, offline as given, with the options the rulebook writes.
func one(offline, options string) []wire.BuildPackage {
	e := wire.BuildEntry{Target: "source", Key: "offline", Severity: wire.SeverityError, Value: wire.Value(offline), Rules: []string{"links"}}
	if options != "" {
		e.Options = wire.Value(options)
	}
	return []wire.BuildPackage{{Entries: []wire.BuildEntry{e}}}
}

func own(text string) []wire.File {
	return []wire.File{{Path: ownFile, Data: wire.Bytes{Data: []byte(text)}}}
}

func builtKeys(t *testing.T, req wire.BuildRequest) map[string]any {
	t.Helper()
	out, err := (Lychee{}).Build(req)
	if err != nil {
		t.Fatal(err)
	}
	keys := map[string]any{}
	if err := toml.Unmarshal([]byte(out.Files[0].Text), &keys); err != nil {
		t.Fatal(err)
	}
	return keys
}

// The project's value wins over the rulebook's key by key, a list it writes is its own whole, and what it leaves
// unsaid stays the rulebook's.
func TestBuildTakesTheProjectsOwnLines(t *testing.T) {
	keys := builtKeys(t, wire.BuildRequest{
		Packages: one("true", `{"exclude":["a","b"],"max_retries":2}`),
		Own:      own("offline = false\nexclude = [\"c\"]\nuser_agent = \"x\"\n"),
	})
	got, err := json.Marshal(keys)
	if err != nil {
		t.Fatal(err)
	}
	if want := `{"exclude":["c"],"max_retries":2,"offline":false,"user_agent":"x"}`; string(got) != want {
		t.Fatalf("built %s, want %s", got, want)
	}
	if keys := builtKeys(t, wire.BuildRequest{Own: own("offline = false\n")}); keys["offline"] != false {
		t.Fatalf("with no entry the project's line is not built: %v", keys)
	}
}

func TestBuildRefusesOwnLines(t *testing.T) {
	for name, c := range map[string]struct{ text, path, says string }{
		"a key that runs a command":      {"preprocess = { command = \"x\" }\n", "/own/0", "runs a command over each file"},
		"a key the plugin does not know": {"brand_new = 1\n", "/own/0", "brand_new"},
		"the cache":                      {"cache = true\n", "/own/0", "cache = true"},
		"no TOML":                        {"=\n", "/own/0", "does not parse"},
	} {
		_, err := (Lychee{}).Build(wire.BuildRequest{Packages: one("true", ""), Own: own(c.text)})
		e, ok := err.(*wire.Error)
		if !ok || e.Path != c.path || !strings.Contains(e.Message, c.says) {
			t.Errorf("%s: %v", name, err)
		}
	}
	_, err := (Lychee{}).Build(wire.BuildRequest{Own: append(own(""), own("")...)})
	if e, ok := err.(*wire.Error); !ok || e.Path != "/own/1" {
		t.Errorf("two own files: %v", err)
	}
}

func verdicts(t *testing.T, options, text string) []wire.CompareLine {
	t.Helper()
	out, err := (Lychee{}).Compare(wire.CompareRequest{Packages: one("true", options), Own: own(text)})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Unread) > 0 {
		t.Fatalf("unread: %v", out.Unread)
	}
	return out.Lines
}

// Each of the five settings that can keep a link from being checked is weaker where it narrows what is checked, and
// not where it narrows nothing.
func TestCompareNamesWhatAnOwnLineWeakens(t *testing.T) {
	for _, c := range []struct {
		options, line string
		want          wire.Verdict
	}{
		{"", `scheme = ["https"]`, wire.VerdictWeaker},
		{`{"scheme":["http","https"]}`, `scheme = ["https"]`, wire.VerdictWeaker},
		{`{"scheme":["https"]}`, `scheme = ["http", "https"]`, wire.VerdictStricter},
		{`{"scheme":["https"]}`, `scheme = []`, wire.VerdictStricter},
		{"", `scheme = []`, wire.VerdictExtra},
		{"", `include = ["a"]`, wire.VerdictWeaker},
		{`{"include":["a","b"]}`, `include = ["a"]`, wire.VerdictWeaker},
		{`{"include":["a"]}`, `include = ["a", "b"]`, wire.VerdictStricter},
		{"", `remap = ["a b"]`, wire.VerdictWeaker},
		{`{"remap":["a b"]}`, `remap = ["a c"]`, wire.VerdictWeaker},
		{`{"remap":["a b","c d"]}`, `remap = ["a b"]`, wire.VerdictStricter},
		{"", `extensions = ["md"]`, wire.VerdictWeaker},
		{"", `extensions = []`, wire.VerdictWeaker},
		{`{"extensions":["md","html"]}`, `extensions = ["md"]`, wire.VerdictWeaker},
		{`{"extensions":["md"]}`, `extensions = ["md", "html"]`, wire.VerdictStricter},
		{"", `fallback_extensions = ["md"]`, wire.VerdictWeaker},
		{`{"fallback_extensions":["md"]}`, `fallback_extensions = ["md", "html"]`, wire.VerdictWeaker},
		{`{"fallback_extensions":["md","html"]}`, `fallback_extensions = ["md"]`, wire.VerdictStricter},
		{"", `scheme = "https"`, wire.VerdictWeaker},
		{`{"max_retries":2}`, `offline = false`, wire.VerdictStricter},
		{"", `base_url = "https://example.com/"`, wire.VerdictWeaker},
		{`{"base_url":"https://example.com/"}`, `base_url = "docs"`, wire.VerdictWeaker},
		{"", `root_dir = "docs"`, wire.VerdictWeaker},
	} {
		lines := verdicts(t, c.options, c.line+"\n")
		if len(lines) != 1 || lines[0].Verdict != c.want {
			t.Errorf("%s over %s: %+v, want %s", c.line, c.options, lines, c.want)
			continue
		}
		if c.want == wire.VerdictWeaker && (lines[0].Looser == nil || !*lines[0].Looser || lines[0].Rule != "links" || lines[0].Line != 1) {
			t.Errorf("%s: %+v", c.line, lines[0])
		}
	}
}

func TestTheOwnFileIsTheManifests(t *testing.T) {
	data, err := os.ReadFile("5.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Build struct {
			Own string `json:"own"`
		} `json:"build"`
	}
	if err := json.Unmarshal(data, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.Build.Own != ownName {
		t.Fatalf("build.own is %q", manifest.Build.Own)
	}
}
