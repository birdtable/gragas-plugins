package main

import (
	"encoding/json"
	"reflect"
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

// TestTheLaidFileReadsTheSameAsJSONAndAsYAML: text that the two read differently is either laid in a form both read
// alike, or refused. Each case is a project's own string or key, merged into the preset.
func TestTheLaidFileReadsTheSameAsJSONAndAsYAML(t *testing.T) {
	r, err := presetWith(t, theirSettings, theirLinters...)
	if err != nil {
		t.Fatal(err)
	}
	sameAsYAML(t, []byte(r.Files[0].Text))
	for name, project := range map[string]string{
		"a surrogate pair":  `{"run": {"build-tags": ["a\ud83d\ude00"]}}`,
		"a DEL, escaped":    `{"run": {"build-tags": ["a\u007f"]}}`,
		"a DEL, raw":        "{\"run\": {\"build-tags\": [\"a\x7f\"]}}",
		"a C1 control":      `{"run": {"build-tags": ["a\u0080"]}}`,
		"a duplicate key":   `{"run": {"tests": true, "tests": true}}`,
		"a next line":       `{"run": {"build-tags": ["a\u0085b"]}}`,
		"a next line, raw":  "{\"run\": {\"build-tags\": [\"a\u0085b\"]}}",
		"a line separator":  `{"run": {"build-tags": ["a\u2028b"]}}`,
		"a byte order mark": `{"run": {"build-tags": ["a\ufeffb"]}}`,
		"plain non-ASCII":   "{\"run\": {\"build-tags\": [\"a\u00e9\U0001F600\\tb\"]}}",
	} {
		t.Run(name, func(t *testing.T) {
			resp, err := newTest(t).Merge(wire.MergeRequest{ToolVersion: "2.15.0",
				Preset:  []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(r.Files[0].Text)}}},
				Project: []wire.File{{Path: mergeFile, Data: wire.Bytes{Data: []byte(project)}}}})
			if err != nil {
				t.Logf("refused: %v", err)
				return
			}
			sameAsYAML(t, []byte(resp.Files[0].Text))
		})
	}
}

// TestARulebooksNextLineIsNotLaid: settings.json's own text is held to the same as a project's.
func TestARulebooksNextLineIsNotLaid(t *testing.T) {
	_, err := presetWith(t, `{"run": {"build-tags": ["a\u0085b"]}}`, "govet")
	refusedIn(t, err, "U+0085")
}
