package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// TestTextIsWhatADecodeWrites holds text to the decode and encode it does without for strings, lists and mappings.
func TestTextIsWhatADecodeWrites(t *testing.T) {
	for _, src := range []string{
		`a: {}`,
		`a: []`,
		`a: {pkg: example.test/widget, desc: take the sprocket}`,
		`a: {b: x, B: y, a: z, _: w, "10": t, "9": n}`,
		`a: [{z: [x, {y: w, b: c}], a: d}, e]`,
		`a: {b: 1, a: x}`,
		`a: [x, true, null, 0x10, 1.50, 2026-12-28]`,
		`a: {1: x, 0: y}`,
		`a: {true: x, b: y}`,
		`a: {b: "say \"x\"", a: 'back\slash'}`,
		`a: {b: "tab	and é <&>", "é": x}`,
		`a: ["a\u2028b"]`,
	} {
		doc, err := document([]byte(src))
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		n := valueAt(doc, []string{"a"})
		var v any
		if err := n.Decode(&v); err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		var b bytes.Buffer
		enc := json.NewEncoder(&b)
		enc.SetEscapeHTML(false)
		// What cannot be written as JSON is said by the node's own value.
		want := n.Value
		if err := enc.Encode(v); err == nil {
			want = strings.TrimSuffix(b.String(), "\n")
		}
		if got := text(n); got != want {
			t.Errorf("%s: text is %s, want %s", src, got, want)
		}
	}
	// A key written twice in a node that no document check has read is left to the decode, which refuses it.
	twice := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Value: "as it was"}
	for _, s := range []string{"b", "x", "b", "y"} {
		twice.Content = append(twice.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s})
	}
	if got := text(twice); got != "as it was" {
		t.Errorf("a key written twice: text is %s", got)
	}
	// So is a key that is a list, which JSON has no way to write.
	list := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	listed := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map", Value: "as it was", Content: []*yaml.Node{list, twice.Content[1]}}
	if got := text(listed); got != "as it was" {
		t.Errorf("a list as a key: text is %s", got)
	}
}
