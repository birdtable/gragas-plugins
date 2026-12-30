package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestThePlacedFileIsReadByOneStrictRule: the rows the program that reads the same file holds too. Risk: the two read
// one file differently, and a run passes for a rule nothing held it to.
func TestThePlacedFileIsReadByOneStrictRule(t *testing.T) {
	for text, says := range map[string]string{
		``:                                         "an object is wanted",
		`{"flag": {}}`:                             "no key",
		`{"Flags": {}}`:                            "no key",
		`{"On": []}`:                               "no key",
		`{"flags": {}}`:                            "no on key",
		`{}`:                                       "no on key",
		`{"on": ["aa"]}`:                           "no flags key",
		`{"on": [], "flags": {}}`:                  "on is empty",
		`{"on": null, "flags": {}}`:                "a list is wanted",
		`{"on": "aa", "flags": {}}`:                "a list is wanted",
		`{"on": [1], "flags": {}}`:                 "a string is wanted",
		`{"on": [null], "flags": {}}`:              "a string is wanted",
		`{"on": ["aa.b"], "flags": {}}`:            "no analyzer's name",
		`{"on": [""], "flags": {}}`:                "no analyzer's name",
		`{"on": ["aa", "aa"], "flags": {}}`:        "given twice",
		`{"on": ["aa"], "on": ["aa"]}`:             "given twice",
		`{"on": ["aa"], "flags": {}, "flags": {}}`: "given twice",
		`{"on": ["aa"], "flags": {"aa.b": "1", "aa.b": "2"}}`: "given twice",
		`{"on": ["aa"], "flags": {"nodot": "1"}}`:             "no <analyzer>.<flag>",
		`{"on": ["aa"], "flags": {"b.c": "1"}}`:               "is not in on",
		`{"on": ["aa"], "flags": {"aa.b": null}}`:             "a string is wanted",
		`{"on": ["aa"], "flags": {"aa.b": 1}}`:                "a string is wanted",
		`{"on": ["aa"], "flags": {"aa.b": ""}}`:               "is empty",
		`{"on": ["aa"], "flags": {"aa.b": "1"`:                "unexpected end of JSON",
		`{"on": ["aa"], "flags": {}} }`:                       "more than one value",
		`{"build": "-x", "on": ["aa"], "flags": {}}`:          "not an import path",
		`{"on": ["n"], "flags": {}}`:                          "is a flag of go vet",
		`{"on": ["vettool"], "flags": {}}`:                    "is a flag of go vet",
		`{"on": ["aa"], "flags": {"toolexec.b": "1"}}`:        "is a flag of go vet",
		// what is found as a name is read comes first
		`{"on": ["n", "n"], "flags": {}}`:       "is a flag of go vet",
		`{"flags": {"b.c": "1"}, "on": ["aa"]}`: "is not in on",
		`{"flags": {"b.c": "1"}, "on": ["aa"]`:  "unexpected end of JSON",
	} {
		if a, err := parsePlaced(text); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %+v, %v; want %q", text, a, err, says)
		}
	}
}

// TestEveryFlagOfGoVetIsNoAnalyzer: go vet takes -<name>=true as its own, so -n=true runs nothing and ends green.
func TestEveryFlagOfGoVetIsNoAnalyzer(t *testing.T) {
	for _, name := range strings.Fields("C V a asan asmflags buildmode buildvcs c compiler cover covermode coverpkg diff fix flags gccgoflags gcflags installsuffix json ldflags linkshared mod modcacherw modfile msan n overlay p pgo pkgdir race tags toolexec trimpath v vettool work x all source debug-actiongraph debug-runtime-trace debug-trace") {
		if _, err := parsePlaced(`{"on": ["` + name + `"], "flags": {}}`); err == nil || !strings.Contains(err.Error(), "is a flag of go vet") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// two is a go.mod with two tool lines of one name.
const two = "module x\ntool (\n\texample.test/a/cmd/one\n\texample.test/b/cmd/one\n)\n"

func withPlaced(gomod, text string) wire.Result {
	return read(file("tools/go.mod", gomod), file(placedAt, text))
}

// TestPlanTakesTheFileOnAndItsFlags: the named build is asked for, and go vet runs the analyzers in on and no other,
// with their flags, in one order. Risk: a project is failed for rules it does not follow, or held to none.
func TestPlanTakesTheFileOnAndItsFlags(t *testing.T) {
	have := withPlaced(two, `{"build": "example.test/b/cmd/one", "on": ["zz", "aa"], "flags": {"zz.b": "2", "aa.c": "x,y"}}`)
	first, err := GoVet{}.Plan(plan(1, have))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(first.Steps[1].Run.Argv, " "); got != "tool -modfile=tools/go.mod -n example.test/b/cmd/one" {
		t.Errorf("asked %q", got)
	}
	if n := len(first.Steps[1].Run.Place); n != 1 {
		t.Errorf("%d files placed, want go.mod alone", n)
	}
	then, err := GoVet{}.Plan(plan(2, have, ran(0, "/cache/one\n", "")))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(then.Steps[0].Run.Argv, " "); got != "vet -json -vettool=/cache/one -aa=true -zz=true -aa.c=x,y -zz.b=2 ./..." {
		t.Errorf("ran %q", got)
	}
	for text, says := range map[string]string{
		`{"build": "example.test/c/cmd/one", "on": ["aa"], "flags": {}}`: "has no tool line",
		`{"on": ["aa"], "flags": {}}`:                                    "options name it",
		`{"flags": {}}`:                                                  "no on key",
	} {
		if _, err := (GoVet{}).Plan(plan(1, withPlaced(two, text))); err == nil || !strings.Contains(err.Error(), says) {
			t.Errorf("%s: %v, want %q", text, err, says)
		}
	}
}

// TestPlanWithNoPlacedFileIsNoRun, in either round that reads it. Risk: a project whose file is gone is vetted with
// every analyzer of the build and no flag.
func TestPlanWithNoPlacedFileIsNoRun(t *testing.T) {
	have := read(file("tools/go.mod", mod))
	for _, req := range []wire.PlanRequest{plan(1, have), plan(2, have, ran(0, "/cache/one\n", ""))} {
		if _, err := (GoVet{}).Plan(req); err == nil || !strings.Contains(err.Error(), placedAt+" is not there") {
			t.Errorf("round %d: %v", req.Round, err)
		}
	}
}
