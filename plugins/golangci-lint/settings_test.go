package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// presetWith is the preset over the rulebook's settings.yml of this text, for one error entry of each linter named.
func presetWith(t *testing.T, settings string, linters ...string) (wire.PresetResponse, error) {
	t.Helper()
	var entries []wire.PresetEntry
	for _, k := range linters {
		entries = append(entries, wire.PresetEntry{Key: k, Target: "source", Severity: wire.SeverityError, Rules: []string{"r." + k}})
	}
	return newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Mark: "", Entries: entries,
		Inputs: []wire.File{{Path: "settings.yml", Data: wire.Bytes{Data: []byte(settings)}}}})
}

// refusedIn holds err to a refusal at settings.yml that says each of the words.
func refusedIn(t *testing.T, err error, words ...string) {
	t.Helper()
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/inputs/0/data" {
		t.Errorf("want a refusal at /inputs/0/data, got %v", err)
		return
	}
	for _, w := range append([]string{"settings.yml"}, words...) {
		if !strings.Contains(we.Message, w) {
			t.Errorf("the refusal does not say %q: %s", w, we.Message)
		}
	}
}

const theirSettings = `{
	"linters": {
		"settings": {
			"depguard": {"rules": {"main": {"deny": [{"pkg": "os/exec", "desc": "no"}]}}},
			"forbidigo": {"forbid": [{"pattern": "^print"}]},
			"govet": {"enable": ["shadow"]},
			"funlen": {"lines": 80}
		},
		"exclusions": {"rules": [{"path": "_test\\.go", "linters": ["funlen"]}]}
	},
	"run": {"timeout": "5m"}
}`

var theirLinters = []string{"depguard", "forbidigo", "funlen"}

// TestThePresetIsSettingsJSONWithTheBindings: the placed file holds what the rulebook's settings.yml says, the list and
// the severities of the bindings, and the fixed keys.
func TestThePresetIsSettingsJSONWithTheBindings(t *testing.T) {
	r, err := presetWith(t, theirSettings, theirLinters...)
	if err != nil {
		t.Fatal(err)
	}
	doc := parsed(t, r)
	got, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"issues":{"max-issues-per-linter":0,"max-same-issues":0,"uniq-by-line":false},"linters":{"enable":["depguard","forbidigo","funlen"],"exclusions":{"rules":[{"linters":["funlen"],"path":"_test\\.go"}]},"settings":{"depguard":{"rules":{"main":{"deny":[{"desc":"no","pkg":"os/exec"}]}}},"forbidigo":{"forbid":[{"pattern":"^print"}]},"funlen":{"lines":80},"govet":{"enable":["shadow"]}}},"run":{"relative-path-mode":"wd","timeout":"5m"},"severity":{"default":"error"},"version":"2"}`
	if string(got) != want {
		t.Errorf("the preset is\n%s\nwant\n%s", got, want)
	}
}

func TestAPresetWithoutSettingsJSONIsRefused(t *testing.T) {
	_, err := newTest(t).Preset(wire.PresetRequest{ToolVersion: "2.15.0", Inputs: []wire.File{}})
	var we *wire.Error
	if !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/inputs" || !strings.Contains(we.Message, "settings.yml") {
		t.Errorf("want a refusal at /inputs naming settings.yml, got %v", err)
	}
}

// TestSettingsJSONMayNotSayWhatIsDecidedElsewhere: the bindings and the plugin write these keys.
func TestSettingsJSONMayNotSayWhatIsDecidedElsewhere(t *testing.T) {
	for key, settings := range map[string]string{
		"version":                      `{"version": "2"}`,
		"severity":                     `{"severity": {"default": "warning"}}`,
		"linters.enable":               `{"linters": {"enable": []}}`,
		"linters.disable":              `{"Linters": {"Disable": ["govet"]}}`,
		"linters.default":              `{"linters.default": "none"}`,
		"linters.fast-only":            `{"linters": {"fast-only": true}}`,
		"issues.max-issues-per-linter": `{"issues": {"max-issues-per-linter": 5}}`,
		"issues.max-same-issues":       `{"issues": {"max-same-issues": 0}}`,
		"issues.uniq-by-line":          `{"issues": {"uniq-by-line": true}}`,
		"run.relative-path-mode":       `{"run": {"relative-path-mode": "cfg"}}`,
	} {
		t.Run(key, func(t *testing.T) {
			_, err := presetWith(t, settings, "errcheck")
			refusedIn(t, err, key)
		})
	}
}

// TestASettingsBlockForALinterThatDoesNotRunIsLeftOutAndSaid: it would do nothing, and a rule retired or two bindings in
// conflict take a linter out of the entries, so the preset is not refused for it. A linter the tool runs by default runs
// with no binding, so its block stays. A name that is no linter is refused.
func TestASettingsBlockForALinterThatDoesNotRunIsLeftOutAndSaid(t *testing.T) {
	for _, settings := range []string{
		`{"linters": {"settings": {"gosec": {"severity": "low"}, "funlen": {"lines": 80}}}}`,
		`{"linters": {"Settings": {"Gosec": {"severity": "low"}, "funlen": {"lines": 80}}}}`,
	} {
		r, err := presetWith(t, settings, "funlen")
		if err != nil {
			t.Fatalf("%s: %v", settings, err)
		}
		if got := r.Files[0].Text; strings.Contains(strings.ToLower(got), "gosec") || !strings.Contains(got, `"lines": 80`) {
			t.Errorf("%s: want the block of gosec left out and the one of funlen kept:\n%s", settings, got)
		}
		if len(r.Notes) != 1 || !strings.Contains(r.Notes[0], "linters.settings.gosec") {
			t.Errorf("%s: want one note naming gosec, got %q", settings, r.Notes)
		}
	}
	for _, name := range []string{"custom", "nosuchlinter", "gofumpt", "gosimple"} {
		_, err := presetWith(t, `{"linters": {"settings": {"`+name+`": {}}}}`, "funlen")
		refusedIn(t, err, name)
	}
	for _, linter := range []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused", "funlen"} {
		r, err := presetWith(t, `{"linters": {"settings": {"`+linter+`": {"x": 1}}}}`, "funlen")
		if err != nil || len(r.Notes) != 0 || !strings.Contains(r.Files[0].Text, `"x": 1`) {
			t.Errorf("%s: want the block kept and no note, got %v %q", linter, err, r.Notes)
		}
	}
}

// TestTheDefaultLintersAreTheOnesReadFromTheTool: the five golangci-lint 2.15.0, the lowest version served, puts in
// the group standard (pkg/lint/lintersdb/builder_linter.go). A lower bound that moves is a list to read again.
func TestTheDefaultLintersAreTheOnesReadFromTheTool(t *testing.T) {
	if got, want := standardLinters(), []string{"errcheck", "govet", "ineffassign", "staticcheck", "unused"}; !slices.Equal(got, want) {
		t.Errorf("standard.yaml holds %v, and 2.15.0 runs %v", got, want)
	}
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		ToolVersions string `json:"tool_versions"`
		Preset       struct {
			Inputs []string `json:"inputs"`
		} `json:"preset"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(m.ToolVersions, ">=2.15.0 ") {
		t.Errorf("the manifest serves %q: read the tool's default linters at its lowest version", m.ToolVersions)
	}
	if !slices.Equal(m.Preset.Inputs, []string{"settings.yml"}) {
		t.Errorf("the manifest's preset.inputs is %v", m.Preset.Inputs)
	}
}

func TestSettingsIsOneMappingReadStrictly(t *testing.T) {
	for name, settings := range map[string]string{
		"two documents":           "run: {}\n---\nissues: {}\n",
		"an alias":                "run: &r {}\nissues: *r\n",
		"a list":                  `[]`,
		"a key twice":             `{"run": {}, "run": {}}`,
		"two keys as one":         `{"run": {"tests": true, "Tests": false}}`,
		"linters null":            `{"linters": null}`,
		"linters a string":        `{"linters": "govet"}`,
		"settings a list":         `{"linters": {"settings": []}}`,
		"issues a string":         `{"issues": "new"}`,
		"run null":                `{"run": null}`,
		"a cased linters":         `{"Linters": {"exclusions": {}}}`,
		"a key outside ASCII":     "{\"r\u00fcn\": {}}",
		"a dotted settings key":   `{"linters": {"settings.funlen": {"lines": 80}}}`,
		"a dotted exclusions key": `{"linters": {"exclusions.generated": "lax"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := presetWith(t, settings, "errcheck")
			refusedIn(t, err)
		})
	}
	if _, err := presetWith(t, "{\n\t\"run\": {\n\t\t\"timeout\": \"5m\"\n\t}\n}\n", "errcheck"); err != nil {
		t.Errorf("a file indented with tabs: %v", err)
	}
}

// TestAProjectIsHeldToWhatSettingsJSONSays: what settings.yml sets is the rulebook's, so project.yml adds to it and
// takes nothing out.
func TestAProjectIsHeldToWhatSettingsJSONSays(t *testing.T) {
	r, err := presetWith(t, theirSettings, theirLinters...)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(project string) (wire.MergeResponse, error) {
		return newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(r.Files[0].Text)}}},
			Project: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(project)}}}})
	}
	added, err := merge(`{"linters": {"settings": {
		"depguard": {"rules": {"main": {"deny": [{"pkg": "unsafe", "desc": "too"}]}}},
		"forbidigo": {"forbid": [{"pattern": "^panic$"}]},
		"funlen": {"statements": 40}}}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`"os/exec"`, `"unsafe"`, `"^print"`, `"^panic$"`, `"lines"`, `"statements"`} {
		if !strings.Contains(added.Files[0].Text, w) {
			t.Errorf("the merged file lost %s:\n%s", w, added.Files[0].Text)
		}
	}
	for name, project := range map[string]string{
		"a setting":           `{"linters": {"settings": {"funlen": {"lines": 200}}}}`,
		"a deny rewritten":    `{"linters": {"settings": {"depguard": {"rules": {"main": {"deny": [{"pkg": "os/exec", "desc": "yes"}]}}}}}}`,
		"an allow":            `{"linters": {"settings": {"depguard": {"rules": {"main": {"allow": ["os/exec"]}}}}}}`,
		"a list cut":          `{"linters": {"settings": {"govet": {"enable": []}}}}`,
		"an exclusion of all": `{"linters": {"exclusions": {"rules": [{"path": ".*", "linters": ["funlen"]}]}}}`,
		"a cap":               `{"issues": {"max-same-issues": 3}}`,
		"a path mode":         `{"run": {"relative-path-mode": "cfg"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := merge(project)
			var we *wire.Error
			if !errors.As(err, &we) || we.Code != wire.CodeRefused {
				t.Errorf("want a refusal, got %v", err)
			}
		})
	}
}

// TestAProjectAddsRowsToTheRulebooksExclusionsAndBlockedModules: without a join, a project's list replaces the
// rulebook's, so it would have to repeat every row of it first.
func TestAProjectAddsRowsToTheRulebooksExclusionsAndBlockedModules(t *testing.T) {
	r, err := presetWith(t, `{"linters": {
		"settings": {"gomodguard_v2": {"blocked": [{"module": "github.com/pkg/errors", "reason": "old"}]}},
		"exclusions": {"rules": [{"path": "_test\\.go", "linters": ["funlen"]}]}}}`, "funlen", "gomodguard_v2")
	if err != nil {
		t.Fatal(err)
	}
	merge := func(project string) (wire.MergeResponse, error) {
		return newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(r.Files[0].Text)}}},
			Project: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(project)}}}})
	}
	added, err := merge(`{"linters": {
		"settings": {"gomodguard_v2": {"blocked": [{"module": "github.com/old/lib", "reason": "retired"}]}},
		"exclusions": {"rules": [{"path": "^internal/gen/", "linters": ["funlen"]}]}}}`)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{`github.com/pkg/errors`, `github.com/old/lib`, `_test\\.go`, `^internal/gen/`} {
		if !strings.Contains(added.Files[0].Text, w) {
			t.Errorf("the merged file lacks %s:\n%s", w, added.Files[0].Text)
		}
	}
	for name, project := range map[string]string{
		"a module rewritten":  `{"linters": {"settings": {"gomodguard_v2": {"blocked": [{"module": "github.com/pkg/errors", "reason": "fine"}]}}}}`,
		"an exclusion of all": `{"linters": {"exclusions": {"rules": [{"path": ".*", "linters": ["funlen"]}]}}}`,
	} {
		t.Run(name, func(t *testing.T) {
			_, err := merge(project)
			var we *wire.Error
			if !errors.As(err, &we) || we.Code != wire.CodeRefused {
				t.Errorf("want a refusal, got %v", err)
			}
		})
	}
}

// TestAProjectsExclusionRowSparesNamedFindingsInOnePlace: an exclusion row is the one form of a project's exception. It
// names its linters and a path, and for a linter with several kinds of rule in the rulebook's settings it names the
// finding too, so one row cannot spare the whole linter in a folder.
func TestAProjectsExclusionRowSparesNamedFindingsInOnePlace(t *testing.T) {
	r, err := presetWith(t, theirSettings, theirLinters...)
	if err != nil {
		t.Fatal(err)
	}
	merge := func(row string) error {
		_, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
			Preset:  []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(r.Files[0].Text)}}},
			Project: []wire.File{{Path: ".golangci.yml", Data: wire.Bytes{Data: []byte(`{"linters": {"exclusions": {"rules": [` + row + `]}}}`)}}}})
		return err
	}
	for _, row := range []string{
		`{"path": "^cmd/tool/", "linters": ["depguard"], "text": "from list 'main'"}`,
		`{"path": "^cmd/tool/", "linters": ["forbidigo"], "source": "^print\\("}`,
		`{"path": "^cmd/tool/", "linters": ["funlen"]}`,
	} {
		if err := merge(row); err != nil {
			t.Errorf("%s: %v", row, err)
		}
	}
	for row, word := range map[string]string{
		`{"path": "^cmd/tool/", "text": "from list 'main'"}`:            "names no linter",
		`{"path": "^cmd/tool/", "linters": [], "text": "x"}`:            "names no linter",
		`{"linters": ["funlen"]}`:                                       "path",
		`{"linters": ["gosec"], "text": "G101"}`:                        "path",
		`{"path": "^cmd/tool/", "linters": ["depguard"]}`:               `"text":"from list 'cli-flags'"`,
		`{"path": "^cmd/tool/", "linters": ["funlen", "Forbidigo"]}`:    "forbidigo",
		`{"path": "^cmd/tool/", "linters": ["depguard"], "text": ".*"}`: "text or source",
		`{"path": "^cmd/tool/", "linters": ["depguard"], "source": ""}`: "text or source",
	} {
		var we *wire.Error
		if err := merge(row); !errors.As(err, &we) || we.Code != wire.CodeRefused || !strings.Contains(we.Message, word) {
			t.Errorf("%s: want a refusal that says %s, got %v", row, word, err)
		}
	}
}
