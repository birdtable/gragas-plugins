package main

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

func TestCompareAProjectsOwnFile(t *testing.T) {
	const head = "{\n  // ours\n  \"linter\": {\"rules\": {\"complexity\": {\n    \"noExcessiveCognitiveComplexity\": "
	const tail = ",\n  }}},\n}\n"
	out, _ := build(t, request(entry("20")))
	var built []wire.File
	for _, f := range out.Files {
		built = append(built, file(f.Path, f.Text))
	}
	for own, want := range map[string]string{
		`{"level": "error", "options": {"maxAllowedComplexity": 20}}`: "4 covered 20 20",
		`{"level": "error", "options": {"maxAllowedComplexity": 25}}`: "4 weaker 20 25",
		`{"level": "error", "options": {"maxAllowedComplexity": 10}}`: "4 stricter 20 10",
		`"error"`: "4 stricter 20 15",
		`"warn"`:  `4 weaker "error" "warn"`,
		`"off"`:   `4 weaker "error" "off"`,
	} {
		got, err := Biome{}.Compare(wire.CompareRequest{Packages: request(entry("20")).Packages, Built: built, Own: []wire.File{file("web/biome.json", head+own+tail)}})
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Lines) != 1 || len(got.Missing) != 0 || len(got.Unread) != 0 {
			t.Fatalf("%s: %+v", own, got)
		}
		l := got.Lines[0]
		if said := fmt.Sprintf("%d %s %s %s", l.Line, l.Verdict, l.Ours, l.Theirs); said != want {
			t.Errorf("%s: %q, want %q", own, said, want)
		}
	}
}

func TestCompareSaysWhatItDoesNotSee(t *testing.T) {
	got, err := Biome{}.Compare(wire.CompareRequest{
		Packages: request(entry("20")).Packages,
		Own:      []wire.File{file("biome.json", `{"extends": ["x"]}`), file("b/biome.jsonc", `{`)},
	})
	if err != nil {
		t.Fatal(err)
	}
	want(t, fmt.Sprint(len(got.Unseen), len(got.Unread), got.Missing), "1 1 [{ts.size.1 []}]")
}
