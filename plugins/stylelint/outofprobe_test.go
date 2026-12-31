package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareSaysNothingOfAScopeTheProbeIsNotIn: the print of one probe cannot show a rule of the built file whose
// scope the probe is not in, so it is not missing.
func TestCompareSaysNothingOfAScopeTheProbeIsNotIn(t *testing.T) {
	entry := preset("color-no-hex", "", "scoped")
	entry.Files = []string{"src/**"}
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry}}},
		Own: []wire.File{{Path: ".stylelintrc.json",
			Data: wire.Bytes{Data: []byte(`{"extends":["./.gragas/presets/stylelint/stylelint.config.mjs"]}`)}}},
		Results: []wire.Result{ran(0, `{"rules":{}}`, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Missing) != 0 || len(out.Lines) != 0 || len(notSeen(out)) != 1 {
		t.Errorf("missing %+v, lines %+v, not seen %+v", out.Missing, out.Lines, notSeen(out))
	}
}

// TestCompareSaysMissingWhereACommentAloneNamesTheBuiltFiles: a config that names our folder in a comment takes nothing
// of it.
func TestCompareSaysMissingWhereACommentAloneNamesTheBuiltFiles(t *testing.T) {
	entry := preset("color-no-hex", "", "scoped")
	entry.Files = []string{"src/**"}
	out, err := Stylelint{}.Compare(wire.CompareRequest{
		ToolVersion: "18.2.0",
		Packages:    []wire.BuildPackage{{Folder: "", Entries: []wire.BuildEntry{entry}}},
		Own: []wire.File{{Path: ".stylelintrc.yaml",
			Data: wire.Bytes{Data: []byte("# see .gragas/presets/stylelint/\nrules: {}\n")}}},
		Results: []wire.Result{ran(0, `{"rules":{}}`, "", "")},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Missing) != 1 {
		t.Errorf("missing %+v, lines %+v, not seen %+v", out.Missing, out.Lines, notSeen(out))
	}
}
