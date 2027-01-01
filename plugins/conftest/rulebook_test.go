package main

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// written is the built file of a policy named name, as a read brings it.
func written(name string) wire.File {
	return file(presetsDir+"/"+name+".rego", header(wire.SeverityError, "")+"package gragas."+name+"\n\ndeny contains \"x\" if input.bad\n")
}

func ran(stdout string) wire.Result {
	exit := 0
	return wire.Result{Round: 1, Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Files: []wire.File{}}
}

func TestTheRulebooksRunStandsApartFromTheProjects(t *testing.T) {
	config := []wire.Config{conf(configFile, "policy = \".gragas/presets/conftest\"\nno-fail = true\n")}
	got, err := Conftest{}.Plan(wire.PlanRequest{Gathered: gathered(config, read(0, 0, written("a"), written("b"))),
		For: wire.ForRun, Target: "config", Round: 1, Fixtures: []string{"--no-fail.json", "f.yml"}})
	if err != nil || len(got.Steps) != 1 {
		t.Fatalf("%+v, %v", got, err)
	}
	argv := got.Steps[0].Run.Argv
	for _, want := range []string{"--capabilities", "--show-builtin-errors", "--no-fail=false", "--suppress-exceptions=false",
		"--quiet=false", "--ignore=", "--data=", "--update=", "--all-namespaces", "--parser=", "--combine",
		"{scratch}/" + presetsDir + "/a.rego", "{scratch}/" + presetsDir + "/b.rego"} {
		if !slices.Contains(argv, want) {
			t.Errorf("no %s in %v", want, argv)
		}
	}
	if end := slices.Index(argv, "--"); end < 0 || !slices.Equal(argv[end+1:], []string{"{scratch}/--no-fail.json", "{scratch}/f.yml"}) {
		t.Errorf("the files do not stand after --: %v", argv)
	}
	if len(got.Steps[0].Run.Place) != 2 {
		t.Errorf("%d files placed", len(got.Steps[0].Run.Place))
	}
}

func TestAProofOverAFileTheScriptLeavesOutDidNotRun(t *testing.T) {
	if got, why := rulebookFindings([]built{{name: "a", severity: wire.SeverityError}}, nil, "/s", []string{"f.yml", "f.toml"}); !strings.Contains(why, "f.toml is none") {
		t.Errorf("%+v, %q", got, why)
	}
}

func TestAFailureOfAPolicyAtWarningDidNotRun(t *testing.T) {
	ours := []built{{name: "a", severity: wire.SeverityWarning}}
	runs := []wire.Result{ran(`[{"filename":"Combined","namespace":"gragas.a","successes":0,"failures":[{"msg":"bad","metadata":{"file":"/s/f"}}]}]`)}
	if got, why := rulebookFindings(ours, runs, "/s", []string{"f.yml"}); !strings.Contains(why, "a failure") {
		t.Errorf("%+v, %q", got, why)
	}
}

func TestARulebookPolicyThatCheckedNothingDidNotRun(t *testing.T) {
	ours := []built{{name: "a", severity: wire.SeverityError}}
	result := func(successes int, more string) []wire.Result {
		return []wire.Result{ran(`[{"filename":"Combined","namespace":"gragas.a","successes":` + strconv.Itoa(successes) + more + `}]`)}
	}
	failed := func(metadata string) []wire.Result {
		return result(0, `,"failures":[{"msg":"bad"`+metadata+`}]`)
	}
	for name, c := range map[string]struct {
		runs []wire.Result
		why  string
	}{
		"passed":             {result(1, ""), ""},
		"a warning at error": {result(0, `,"warnings":[{"msg":"w","metadata":{"file":"/s/f"}}]`), "a warning"},
		"nothing":            {result(0, ""), "checked nothing"},
		"an exception":       {result(1, `,"exceptions":[{"msg":"e"}]`), "exceptions"},
		"no result":          {[]wire.Result{ran(`[]`)}, "checked nothing"},
		"a run too few":      {nil, "runs"},
		"no file named":      {failed(""), "names no file"},
		"a file unasked":     {failed(`,"metadata":{"file":"/scratch/other.yml"}`), "names no file"},
	} {
		_, why := rulebookFindings(ours, c.runs, "/scratch", []string{"f.yml"})
		if (c.why == "") != (why == "") || !strings.Contains(why, c.why) {
			t.Errorf("%s: %q, want %q", name, why, c.why)
		}
	}
	got, why := rulebookFindings(ours, failed(`,"metadata":{"file":"/scratch/f.yml"}`), "/scratch", []string{"f.yml"})
	if why != "" || len(got) != 1 || got[0].Key != "a" || got[0].Path != "f.yml" {
		t.Errorf("a failure: %+v, %q", got, why)
	}
}

func TestAFileOfTheRulebooksFolderIsTheRulebooks(t *testing.T) {
	good := written("a")
	if _, ours, err := split([]wire.Result{read(0, 0, good)}, nil); err != nil || len(ours) != 1 {
		t.Fatalf("%+v, %v", ours, err)
	}
	for name, f := range map[string]wire.File{
		"another name":  file(presetsDir+"/more.rego", good.Data.Text()),
		"no header":     file(presetsDir+"/a.rego", "package gragas.a\n"),
		"a folder down": file(presetsDir+"/x/a.rego", good.Data.Text()),
	} {
		if _, _, err := split([]wire.Result{read(0, 0, f)}, nil); err == nil {
			t.Errorf("%s: no refusal", name)
		}
	}
}

func TestThePlanHoldsTheCapabilities(t *testing.T) {
	text := string(capabilities)
	for _, gone := range []string{"http.send", "net.lookup_ip_addr", "opa.runtime", "rand.intn", "time.now_ns", "json.match_schema", "json.verify_schema", "parse_config"} {
		if strings.Contains(text, `"name":"`+gone) {
			t.Errorf("the capabilities allow %s", gone)
		}
	}
	if !strings.Contains(text, `"allow_net":[]`) || !strings.Contains(text, `"name":"count"`) {
		t.Error("the capabilities hold no empty allow_net, or no count")
	}
}
