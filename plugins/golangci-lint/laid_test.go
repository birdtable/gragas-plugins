package main

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// sameAsYAML holds the laid bytes to one reading: the values a JSON reader takes are the values a YAML reader takes.
// golangci-lint reads golangci.yml as YAML, and the merge writes and reads it as JSON.
func sameAsYAML(t *testing.T, laid []byte) {
	t.Helper()
	var asJSON, asYAML any
	if err := json.Unmarshal(laid, &asJSON); err != nil {
		t.Fatalf("not JSON: %v\n%q", err, laid)
	}
	if err := yaml.Unmarshal(laid, &asYAML); err != nil {
		t.Fatalf("not YAML: %v\n%q", err, laid)
	}
	// A YAML reader takes a whole number as an int and JSON as a float: both are written out again to compare.
	a, errA := json.Marshal(asJSON)
	b, errB := json.Marshal(asYAML)
	if errA != nil || errB != nil || !reflect.DeepEqual(a, b) {
		t.Errorf("as JSON %s (%v)\nas YAML %s (%v)", a, errA, b, errB)
	}
}

// TestTheLaidFileReadsTheSameAsJSONAndAsYAML: text that the two might read differently is either refused, or laid in a
// form both read alike, and each case says which. Each is a project's own file, merged into the preset.
func TestTheLaidFileReadsTheSameAsJSONAndAsYAML(t *testing.T) {
	r, err := presetWith(t, theirSettings, theirLinters...)
	if err != nil {
		t.Fatal(err)
	}
	sameAsYAML(t, []byte(r.Files[0].Text))
	const laid, refused = false, true
	for _, c := range []struct {
		name, project string
		want          bool
	}{
		// "<<" is YAML's merge key, and JSON's quoted string.
		{"a merge key", `{"linters": {"<<": {"disable": ["govet"]}}}`, laid},
		{"not JSON", "run:\n  tests: true\n", refused},
		{"a duplicate key", `{"run": {"tests": true, "tests": true}}`, refused},
		{"two values", `{} {}`, refused},
		{"a surrogate pair", `{"run": {"build-tags": ["a\ud83d\ude00"]}}`, refused},
		{"a DEL, escaped", `{"run": {"build-tags": ["a\u007f"]}}`, refused},
		{"a DEL, raw", "{\"run\": {\"build-tags\": [\"a\x7f\"]}}", refused},
		{"a C1 control", `{"run": {"build-tags": ["a\u0080"]}}`, refused},
		{"a next line", `{"run": {"build-tags": ["a\u0085b"]}}`, refused},
		// Valid JSON that a float cannot hold: the look for line breaks reads past it.
		{"a next line after a number too large", `{"run": {"build-tags": [1e999, "a\u0085b"]}}`, refused},
		{"a next line, raw", "{\"run\": {\"build-tags\": [\"a\u0085b\"]}}", refused},
		{"a line separator", `{"run": {"build-tags": ["a\u2028b"]}}`, refused},
		{"a line separator between blanks", `{"run": {"build-tags": ["a \u2028 b"]}}`, refused},
		{"a paragraph separator between blanks", "{\"run\": {\"build-tags\": [\"a \u2029 b\"]}}", refused},
		{"a byte order mark", `{"run": {"build-tags": ["a\ufeffb"]}}`, laid},
		{"plain non-ASCII", "{\"run\": {\"build-tags\": [\"a\u00e9\U0001F600\\tb\"]}}", laid},
		// A joined list is written a second time, after the SDK's merge.
		{"a next line in a joined list", `{"linters": {"settings": {"forbidigo": {"forbid": [{"pattern": "a\u0085b"}]}}}}`, refused},
		{"a next line in a joined list, raw", "{\"linters\": {\"settings\": {\"forbidigo\": {\"forbid\": [{\"pattern\": \"a\u0085b\"}]}}}}", refused},
		{"non-ASCII in a joined list", "{\"linters\": {\"settings\": {\"forbidigo\": {\"forbid\": [{\"pattern\": \"a\u00e9\U0001F600b\"}]}}}}", laid},
	} {
		t.Run(c.name, func(t *testing.T) {
			resp, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
				Preset:  []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(r.Files[0].Text)}}},
				Project: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(c.project)}}}})
			if (err != nil) != c.want {
				t.Fatalf("refused is %v, want %v: %v", err != nil, c.want, err)
			}
			if err == nil {
				sameAsYAML(t, []byte(resp.Files[0].Text))
				if strings.HasSuffix(c.name, "joined list") && !strings.Contains(resp.Files[0].Text, "^print") {
					t.Errorf("the rulebook's row is gone:\n%s", resp.Files[0].Text)
				}
			}
		})
	}
}

// TestARulebooksNextLineIsNotLaid: settings.json's own text is held to the same as a project's, in a block that is kept
// and in one that is left out because its linter does not run.
func TestARulebooksNextLineIsNotLaid(t *testing.T) {
	for name, settings := range map[string]string{
		"escaped":                  `{"run": {"build-tags": ["a\u0085b"]}}`,
		"raw":                      "{\"run\": {\"build-tags\": [\"a\u0085b\"]}}",
		"a line separator":         `{"run": {"build-tags": ["a \u2028 b"]}}`,
		"after a number too large": `{"run": {"aa": 1e999, "build-tags": ["a\u0085b"]}}`,
		"beside a block out":       "{\"linters\": {\"settings\": {\"funlen\": {\"lines\": 80}}}, \"run\": {\"build-tags\": [\"a\u0085b\"]}}",
	} {
		t.Run(name, func(t *testing.T) {
			_, err := presetWith(t, settings, "govet")
			refusedIn(t, err, "U+0085")
		})
	}
}
