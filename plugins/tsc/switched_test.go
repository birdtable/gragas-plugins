package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// inStrings are the lines a directive inside a string is listed over, and silences none of.
var inStrings = map[string][]int{"forms.ts": {35, 38, 41}}

// TestCommentsCoverWhatTscSilences holds comments to testdata/directives/expected.json, which _npm holds to the pinned
// tsc: a line with an error is silenced exactly when it stands below a listed comment's line and not past its end. A line of
// inStrings is listed and not silenced.
func TestCommentsCoverWhatTscSilences(t *testing.T) {
	var expected map[string]struct{ Errors, Silenced []int }
	data, err := os.ReadFile("testdata/directives/expected.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 {
		t.Fatal("expected.json names no file")
	}
	for name, want := range expected {
		src, err := os.ReadFile(filepath.Join("testdata", "directives", name))
		if err != nil {
			t.Fatal(err)
		}
		got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: name, Data: wire.Bytes{Data: src}}}})
		if err != nil {
			t.Fatal(err)
		}
		for _, line := range want.Errors {
			listed := slices.ContainsFunc(got.Comments, func(c wire.Comment) bool { return c.Line < line && line <= c.EndLine })
			silenced := slices.Contains(want.Silenced, line)
			if slices.Contains(inStrings[name], line) {
				if silenced || !listed {
					t.Errorf("%s line %d: a directive in a string: silenced %v, listed %v", name, line, silenced, listed)
				}
				continue
			}
			if silenced != listed {
				t.Errorf("%s line %d: tsc silences it %v, a listed comment covers it %v", name, line, silenced, listed)
			}
		}
	}
}

// TestCommentsNameADirectiveWhereverItStands holds the comments listed for one file to what reads as a directive in
// it, in a string too. A comment tsc takes for no directive is not listed, although no line with an error stands below
// it.
func TestCommentsNameADirectiveWhereverItStands(t *testing.T) {
	src := "a(); // @ts-ignore\r\n// words @ts-ignore\nconst s = '// @ts-ignore';\nconst r = /[////]/; // @ts-expect-error\nconst t = `${`// @ts-ignore`}`;\n<a<b> />; // @ts-ignore\n//// @ts-ignore\ns.split(/\\//// @ts-ignore\n"
	got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{
		{Path: "a.tsx", Data: wire.Bytes{Data: []byte(src)}},
		{Path: "a.md", Data: wire.Bytes{Data: []byte(src)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var listed []string
	for _, c := range got.Comments {
		listed = append(listed, fmt.Sprintf("%s:%d-%d %s", c.Path, c.Line, c.EndLine, c.Text))
	}
	want := []string{
		"a.tsx:1-3 // @ts-ignore", "a.tsx:3-4 // @ts-ignore';", "a.tsx:4-5 // @ts-expect-error",
		"a.tsx:5-6 // @ts-ignore`}`;", "a.tsx:6-8 // @ts-ignore", "a.tsx:7-8 //// @ts-ignore", "a.tsx:8-8 //// @ts-ignore",
	}
	if !slices.Equal(listed, want) {
		t.Errorf("listed %q, want %q", strings.Join(listed, "; "), want)
	}
}

// TestCommentsEndALineCommentWhereTscEndsALine holds a lone carriage return to end a comment, so that the pragma behind
// it is read. _npm cannot hold it: tsc counts such a file's lines otherwise.
func TestCommentsEndALineCommentWhereTscEndsALine(t *testing.T) {
	src := "// a\r// @ts-nocheck\nexport declare let n: number;\nn = \"x\";\n"
	got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.ts", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 1 || got.Comments[0].Line != 1 || got.Comments[0].EndLine != 3 {
		t.Errorf("%+v", got.Comments)
	}
}

// TestCommentsPassOverSlashesThatAreNoDirective holds a directive at the end of a line of many `//`, and one in the
// block comment the last slash of a run opens.
func TestCommentsPassOverSlashesThatAreNoDirective(t *testing.T) {
	for src, want := range map[string]string{
		strings.Repeat("a // b ", 100) + "////// c // @ts-ignore\n": "// @ts-ignore",
		"///* @ts-ignore */\n":   "/* @ts-ignore */",
		"/////* @ts-ignore */\n": "/* @ts-ignore */",
	} {
		got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.ts", Data: wire.Bytes{Data: []byte(src)}}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Comments) != 1 || got.Comments[0].Text != want {
			t.Errorf("%q: %+v, want %q", src, got.Comments, want)
		}
	}
}

// TestCommentsKeepTheirTextInTheContractsBound holds a long comment to the bound: past it, the answer for every file of
// the request is refused.
func TestCommentsKeepTheirTextInTheContractsBound(t *testing.T) {
	src := "// @ts-ignore " + strings.Repeat("é", textBound) + "\n/* @ts-ignore " + strings.Repeat("x", textBound) + " */\n"
	got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.ts", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 2 {
		t.Fatalf("%d comments", len(got.Comments))
	}
	for _, c := range got.Comments {
		if len(c.Text) > textBound || len(c.Text) < textBound-1 || !utf8.ValidString(c.Text) {
			t.Errorf("line %d: %d bytes of text", c.Line, len(c.Text))
		}
	}
}

// TestCommentsMeasureTheirTextAsItIsSent holds the bound with a byte that is no UTF-8, which is written as three.
func TestCommentsMeasureTheirTextAsItIsSent(t *testing.T) {
	src := "// @ts-ignore \xff" + strings.Repeat("x", textBound) + "\n"
	got, err := Tsc{}.Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.ts", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil || len(got.Comments) != 1 {
		t.Fatal(got, err)
	}
	if sent, err := json.Marshal(got.Comments[0].Text); err != nil || len(sent)-2 > textBound {
		t.Errorf("%d bytes sent, %v", len(sent)-2, err)
	}
}

// TestManifestHandsCommentsTheFilesTheyAreReadIn holds the manifest's comments.files to the extensions Comments reads.
func TestManifestHandsCommentsTheFilesTheyAreReadIn(t *testing.T) {
	named, _ := manifest(t)["comments"].(map[string]any)["files"].([]any)
	var got []string
	for _, f := range named {
		got = append(got, strings.TrimPrefix(fmt.Sprint(f), "**/*"))
	}
	if !slices.Equal(got, commented) {
		t.Errorf("comments.files names %q, Comments reads %q", got, commented)
	}
}
