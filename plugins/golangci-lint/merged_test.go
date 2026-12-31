package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// TestAMergeReadAsJSONIsWhatDocumentGives holds readMerged to document, node for node and refusal for refusal: every
// kind of value, escapes, and what the YAML reader takes another way or not at all.
func TestAMergeReadAsJSONIsWhatDocumentGives(t *testing.T) {
	var walk func(at string, g, w *yaml.Node)
	walk = func(at string, g, w *yaml.Node) {
		if g.Kind != w.Kind || g.Tag != w.Tag || g.Value != w.Value || g.Line != w.Line || g.Style != w.Style ||
			len(g.Content) != len(w.Content) {
			t.Errorf("%s: %q %s %d, want %q %s %d", at, g.Value, g.Tag, g.Style, w.Value, w.Tag, w.Style)
			return
		}
		for i := range g.Content {
			walk(at, g.Content[i], w.Content[i])
		}
	}
	deep := strings.Repeat(`{"a":`, maxDepth+2) + "1" + strings.Repeat("}", maxDepth+2)
	// Each edge of the characters outside ASCII that are read as JSON, as a value and as a key: in is whether it is.
	var edges []string
	for _, e := range []struct {
		r  rune
		in bool
	}{
		{0x9f, false}, {0xa0, true}, {0xe9, true}, {0x2014, true}, {0x2027, true}, {0x2028, false}, {0x2029, false},
		{0x202a, true}, {0xd7ff, true}, {0xe000, true}, {0xfefe, true}, {0xfeff, false}, {0xff00, true},
		{0xfffd, true}, {0xfffe, false}, {0xffff, false}, {0x10000, true}, {0x1f600, true}, {0x10ffff, true},
		{0x80, false}, {0x85, false},
	} {
		for _, in := range []string{`{"a":"x` + string(e.r) + `y"}`, `{"x` + string(e.r) + `y":1}`} {
			if got := asInYAML([]byte(in)); got != e.in {
				t.Errorf("%U is read as JSON: %t, want %t", e.r, got, e.in)
			}
			edges = append(edges, in)
		}
	}
	// A byte that is no UTF-8, a surrogate written as bytes, and keys of such letters about the length past which one
	// is left to document, which itself takes 1022 of them and not 1023.
	edges = append(edges, "{\"a\":\"\xff\"}", "{\"a\":\"\xc3\"}", "{\"a\":\"\xed\xa0\x80\"}")
	for _, n := range []int{500, 501, 1022, 1023} {
		edges = append(edges, `{"`+strings.Repeat("é", n)+`":1}`)
	}
	for _, in := range append(edges,
		`{}`, "{\"a\":[],\"b\":{}}\n",
		`{"a":[1,-3,0,1.0,2.5,1e+30,1E5,-0,18446744073709551615,18446744073709551616,true,false,null]}`,
		`{"a":["","010","yes","~","null","<<","q\"\\\b\f\n\r\t\u0001\u007f\u0085\u2028\u00e9","2026-12-28"],"<<":1}`,
		`{"a":"\/"}`, `{"a":"\ud83d\ude00"}`, `{"a":"\ud800"}`, `{"a":"\u0000"}`,
		"{\"a\":\"\x7f\"}", "{\"a\":\"\u0080\"}", "{\"a\":\"\ufeff\u00e9\U0001f600\"}",
		`{"`+strings.Repeat("k", 2000)+`":1}`, `{"`+strings.Repeat(`\"`, 600)+`":1}`,
		`{"a":1,"a":2}`, `[1]`, `1`, ``, `{`, `{}{}`, deep,
	) {
		got, gotErr := readMerged([]byte(in))
		want, wantErr := document([]byte(in))
		switch at := fmt.Sprintf("%.60q", in); {
		case fmt.Sprint(gotErr) != fmt.Sprint(wantErr):
			t.Errorf("%s: %v, want %v", at, gotErr, wantErr)
		case wantErr == nil:
			walk(at, got, want)
		}
	}
}

// TestAStringAndAnIndentedFileAreWrittenAsTheEncoderWritesThem holds the two writes made without encoding/json to it:
// a string written as it stands, over every ASCII character and some past it, and the built file's indented layout.
func TestAStringAndAnIndentedFileAreWrittenAsTheEncoderWritesThem(t *testing.T) {
	odd := []string{"", "a b", "é", "\u2028", "😀"}
	for c := range 128 {
		odd = append(odd, "a"+string(rune(c))+"z")
	}
	for _, s := range odd {
		var want bytes.Buffer
		enc := json.NewEncoder(&want)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(s); err != nil {
			t.Fatal(err)
		}
		got := text(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: s})
		if got != strings.TrimSuffix(want.String(), "\n") {
			t.Errorf("%q is written %s, want %s", s, got, want.String())
		}
	}
	root, err := document([]byte(`{"a":{},"b":[],"c":[{},[],[1,"x \" y",null,true,1e+30]],"d":{"e":{"f":"<&>"}}}`))
	if err != nil {
		t.Fatal(err)
	}
	var flat, want, got bytes.Buffer
	writeJSON(&flat, root)
	if err := json.Indent(&want, flat.Bytes(), "", "  "); err != nil {
		t.Fatal(err)
	}
	writeIndented(&got, root, 0)
	if got.String() != want.String() {
		t.Errorf("indented:\n%s\nwant:\n%s", got.String(), want.String())
	}
}

// TestAnEscapedLineBreakOfTheProjectsFileIsNotLaid holds the look that mayBreak spares: a break the project's file
// spells with an escape is one in the file as built.
func TestAnEscapedLineBreakOfTheProjectsFileIsNotLaid(t *testing.T) {
	for _, escape := range []string{`\u2028`, `\u2029`, `\u0085`, `\N`, `\L`, `\P`} {
		_, err := newTest(t).Build(wire.BuildRequest{ToolVersion: "2.15.0", Inputs: noSettings(),
			Own:      []wire.File{file(mergeFile, []byte("run:\n  build-tags: [\"a"+escape+"b\"]\n"))},
			Packages: []wire.BuildPackage{}})
		if err == nil || !strings.Contains(err.Error(), "U+0085") {
			t.Errorf("%s: %v, want a refusal for a line break", escape, err)
		}
	}
}
