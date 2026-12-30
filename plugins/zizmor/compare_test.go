package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compareOf is the request gragas sends for a project with text as its own file, none for "".
func compareOf(text string, entries ...wire.PresetEntry) wire.CompareRequest {
	var files []wire.File
	if text != "" {
		files = own(text)
	}
	req := buildOf(files, entries...)
	// A file the build refuses is compared against what is built without it.
	got, err := Zizmor{}.Build(req)
	if err != nil {
		got, err = Zizmor{}.Build(buildOf(nil, entries...))
	}
	if err != nil {
		panic(err)
	}
	return wire.CompareRequest{ToolVersion: "1.32.0", Packages: req.Packages, Results: []wire.Result{}, Own: req.Own,
		Built: []wire.File{{Path: placedName, Data: wire.Bytes{Data: []byte(got.Files[0].Text)}}}}
}

func TestCompare(t *testing.T) {
	ti := wire.PresetEntry{Key: "template-injection", Target: "source", Severity: wire.SeverityError, Rules: []string{"supply.workflows.8"}}
	pin := pinned(`{"any-ref":["o/r/a"]}`)
	for name, c := range map[string]struct {
		text    string
		verdict wire.Verdict
		line    int
	}{
		"off":            {"rules:\n  template-injection:\n    disable: true\n", wire.VerdictWeaker, 3},
		"ignored":        {"rules:\n  template-injection:\n    ignore: [ci.yml]\n", wire.VerdictWeaker, 3},
		"lower":          {"rules:\n  template-injection:\n    remap: {severity: low}\n", wire.VerdictWeaker, 3},
		"the same":       {"rules:\n  template-injection:\n    remap: {severity: high}\n", wire.VerdictCovered, 3},
		"by ref":         {"rules:\n  unpinned-uses:\n    config:\n      policies: {\"actions/*\": ref-pin}\n", wire.VerdictWeaker, 3},
		"the listed one": {"rules:\n  unpinned-uses:\n    config:\n      policies: {o/r/a: ref-pin}\n", wire.VerdictCovered, 3},
		"an audit more":  {"rules:\n  artipacked:\n    disable: true\n", wire.VerdictExtra, 2},
	} {
		got, err := Zizmor{}.Compare(compareOf(c.text, ti, pin))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Lines) != 1 || got.Lines[0].Verdict != c.verdict || got.Lines[0].Line != c.line || len(got.Missing) != 0 || len(got.Unread) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
}

// TestCompareMissing: a built file that does not give an audit of the entries is said, where no line of the
// project's explains it.
func TestCompareMissing(t *testing.T) {
	ti := wire.PresetEntry{Key: "template-injection", Target: "source", Severity: wire.SeverityError, Rules: []string{"supply.workflows.8"}}
	req := compareOf("", ti)
	req.Built[0].Data = wire.Bytes{Data: []byte(`{"rules":{"template-injection":{"disable":true}}}`)}
	got, err := Zizmor{}.Compare(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Missing) != 1 || got.Missing[0].Rule != "supply.workflows.8" {
		t.Errorf("%+v", got)
	}
}

// An audit the entries have off stays disabled in the built file under a project's rule that says nothing of it.
func TestCompareOfAnAuditThatIsOff(t *testing.T) {
	off := wire.PresetEntry{Key: "template-injection", Target: "source", Off: true, Rules: []string{"zizmor.template-injection"}}
	got, err := Zizmor{}.Compare(compareOf("rules:\n  template-injection:\n    ignore: [ci.yml]\n", off))
	if err != nil || len(got.Lines) != 0 {
		t.Errorf("%+v, %v; want no line", got, err)
	}
}

// TestCompareSaysTheWholeValue: a line that loosens says what the project wrote, not a count or the key's name, so that
// a record of it no longer holds once one entry is swapped for another.
func TestCompareSaysTheWholeValue(t *testing.T) {
	ti := wire.PresetEntry{Key: "template-injection", Target: "source", Severity: wire.SeverityError, Rules: []string{"supply.workflows.8"}}
	pin := pinned(`{"any-ref":["o/r/a"]}`)
	for _, c := range []struct{ text, want string }{
		{"rules:\n  template-injection:\n    ignore: [b.yml, a.yml]\n", `"ignore: [\"a.yml\",\"b.yml\"]"`},
		{"rules:\n  unpinned-uses:\n    config:\n      policies: {\"actions/*\": ref-pin}\n", `"policies: {\"actions/*\":\"ref-pin\"}"`},
	} {
		got, err := Zizmor{}.Compare(compareOf(c.text, ti, pin))
		if err != nil {
			t.Fatal(err)
		}
		if len(got.Lines) != 1 || string(got.Lines[0].Theirs) != c.want {
			t.Errorf("%s: lines %+v, want theirs %s", c.text, got.Lines, c.want)
		}
	}
}
