package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configRead is a plan of the config read of text, at round, with what the reads so far gave.
func configRead(t *testing.T, text string, round int, have ...wire.Result) (wire.PlanResponse, error) {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	return p.Plan(wire.PlanRequest{
		For: wire.ForConfig,
		Gathered: wire.Gathered{
			ToolVersion: "6.0.3",
			Config:      []wire.Config{cfg("tsconfig.json", text)}, Have: have,
		},
		Target: "source", Round: round,
	})
}

// given is the result of a read step that found the file at path.
func given(round, step int, path, text string) wire.Result {
	return wire.Result{Round: round, Step: step, Kind: wire.KindRead, Files: []wire.File{{Path: path, Data: wire.Bytes{Data: []byte(text)}}}}
}

// globs are what the read steps of a plan ask for; a run step is a failure.
func globs(t *testing.T, resp wire.PlanResponse) []string {
	t.Helper()
	var out []string
	for _, s := range resp.Steps {
		if s.Read == nil {
			t.Fatalf("got a step that is no read: %+v", s)
		}
		// The names of hidden files are asked too, which is no matter here.
		if strings.Contains(s.Read.Glob, "**/.*") {
			continue
		}
		out = append(out, s.Read.Glob)
	}
	return out
}

func runs(resp wire.PlanResponse) bool {
	return resp.Final && len(resp.Steps) == 1 && resp.Steps[0].Run != nil
}

func TestAnExtendsOfASiblingIsReadThenRun(t *testing.T) {
	text := `{"extends":"./tsconfig.base.json"}`
	first, err := configRead(t, text, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, first); first.Final || !slices.Equal(got, []string{"tsconfig.base.json", tsconfigs}) {
		t.Fatalf("round 0 reads %v, final %v", got, first.Final)
	}
	second, err := configRead(t, text, 1, given(0, 0, "tsconfig.base.json", `{"compilerOptions":{"strict":true}}`))
	if err != nil || !runs(second) {
		t.Fatalf("round 1: %+v, %v; want the run", second, err)
	}
}

func TestAChainOfTwoBasesIsReadInTwoRounds(t *testing.T) {
	text := `{"extends":"./configs/base"}`
	first, err := configRead(t, text, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, first); !slices.Equal(got, []string{"configs/base", "configs/base.json", tsconfigs}) {
		t.Fatalf("round 0 reads %v", got)
	}
	base := given(0, 1, "configs/base.json", `{"extends":"./strict.json"}`)
	second, err := configRead(t, text, 1, base)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, second); !slices.Equal(got, []string{"configs/strict.json"}) {
		t.Fatalf("round 1 reads %v", got)
	}
	third, err := configRead(t, text, 2, base, given(1, 0, "configs/strict.json", `{}`))
	if err != nil || !runs(third) {
		t.Fatalf("round 2: %+v, %v; want the run", third, err)
	}
}

func TestABaseThatIsNotGivenIsRefused(t *testing.T) {
	_, err := configRead(t, `{"extends":"./base.json"}`, 1)
	if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, `"base.json"`) || !strings.HasSuffix(msg, "is not a tracked file: add it to git, then check again") {
		t.Fatalf("refused as %q", msg)
	}
}

func TestABaseIsHeldToTheRefusalsOfTheConfig(t *testing.T) {
	for name, base := range map[string]string{
		"compiler plugin": `{"compilerOptions":{"plugins":[{"name":"x"}]}}`,
		"above":           `{"extends":"../base.json"}`,
	} {
		_, err := configRead(t, `{"extends":"./base.json"}`, 1, given(0, 0, "base.json", base))
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "base.json") {
			t.Errorf("%s: refused as %q", name, msg)
		}
	}
}

func TestAnExtendsAboveTheFolderOrAGlobIsRefused(t *testing.T) {
	for _, to := range []string{"../base.json", "./a/../../base.json", "/base.json", "./*.json", "./{a,b}.json"} {
		_, err := configRead(t, `{"extends":"`+to+`"}`, 0)
		refusal(t, err, "/config/0/data/text")
	}
}

func TestACommentedConfigsBaseIsReadAndHeldToTheRefusals(t *testing.T) {
	text := "\ufeff// the project's own\n{\n  /* the base */\n  \"extends\": \"./base.json\", // beside it\n  \"compilerOptions\": {\"paths\": {\"//*\": [\"a/*/b\",],},},\n}\n"
	first, err := configRead(t, text, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := globs(t, first); !slices.Equal(got, []string{"base.json", tsconfigs}) {
		t.Fatalf("round 0 reads %v", got)
	}
	_, err = configRead(t, text, 1, given(0, 0, "base.json", "{\n// a base\n\"compilerOptions\": {\"plugins\": [],},}"))
	refusal(t, err, "/config/0/data/text")
	_, err = configRead(t, "{\"extends\": \"../up.json\",}", 0)
	refusal(t, err, "/config/0/data/text")
}

func TestOnlyCommentsAndTrailingCommasAreStripped(t *testing.T) {
	for in, want := range map[string]string{
		`{"a":"//not /*one*/ ,}"}`: `{"a":"//not /*one*/ ,}"}`,
		`{"a":"\"//", "b":[1,2,]}`: `{"a":"\"//", "b":[1,2]}`,
		"{\"a\":1, // c\n}":        "{\"a\":1  \n}",
		"{\"a\":1,/* c */\n  }":    "{\"a\":1 \n  }",
		`{"a":1/* c */2}`:          `{"a":1 2}`,
		`{"a":1 /* never closed`:   `{"a":1 /* never closed`,
		`[,]`:                      `[,]`,
		`{"a":1,,}`:                `{"a":1,,}`,
	} {
		if got := string(plain([]byte(in))); got != want {
			t.Errorf("plain(%q) = %q, want %q", in, got, want)
		}
	}
}

// rooted is each form of an extends that tsc takes for a path from the root, in which it turns \ into / first.
var rooted = []string{`/etc/base.json`, `\\etc\\base.json`, `C:/base.json`, `C:\\base.json`, `c:`}

func TestARootedExtendsIsRefusedAsAbsolute(t *testing.T) {
	for _, to := range rooted {
		text := `{"extends":["` + to + `"]}`
		_, err := configRead(t, text, 0)
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "absolute") {
			t.Errorf("%s: a config read refused as %q", to, msg)
		}
		_, err = configRead(t, `{"extends":"./base.json"}`, 1, given(0, 0, "base.json", text))
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "absolute") {
			t.Errorf("%s: in a base refused as %q", to, msg)
		}
		err = refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)})
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "absolute") {
			t.Errorf("%s: a run refused as %q", to, msg)
		}
	}
}

// TestAnExtendsWithAColonIsRefused: no package name holds one, and tsc takes a URL form to its package lookup.
func TestAnExtendsWithAColonIsRefused(t *testing.T) {
	for _, to := range []string{`file:///etc/base.json`, `https://host.invalid/base.json`, `./a:b.json`} {
		text := `{"extends":"` + to + `"}`
		_, err := configRead(t, text, 0)
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "URL") {
			t.Errorf("%s: a config read refused as %q", to, msg)
		}
		err = refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)})
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "URL") {
			t.Errorf("%s: a run refused as %q", to, msg)
		}
	}
}

// TestKeysAreReadByTheirExactNames: tsc knows no "Extends", so it does not stand in for "extends", and of two keys of
// one name nothing says which tsc takes.
func TestKeysAreReadByTheirExactNames(t *testing.T) {
	_, err := configRead(t, `{"extends":"/etc/base.json","Extends":"x"}`, 0)
	refusal(t, err, "/config/0/data/text")
	for _, text := range []string{`{"Extends":"/etc/base.json"}`, `{"References":[1]}`, `{"compilerOptions":{"Plugins":[1]}}`} {
		if err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)}); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
	for _, text := range []string{`{"extends":"/etc/base.json","extends":"x"}`, `{"files":[],"files":[]}`} {
		_, err := configRead(t, text, 0)
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "twice") {
			t.Errorf("%s: a config read refused as %q", text, msg)
		}
		err = refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)})
		refusal(t, err, "/config/0/data/text")
	}
}

func TestAConfigReadRefusesWhatItCannotRead(t *testing.T) {
	for _, text := range []string{`{'extends':'/etc/base.json'}`, `{extends:"/etc/base.json"}`, `[]`, `{} {}`, `{"a":1`} {
		_, err := configRead(t, text, 0)
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, `"tsconfig.json"`) {
			t.Errorf("%s: refused as %q", text, msg)
		}
		_, err = configRead(t, `{"extends":"./base.json"}`, 1, given(0, 0, "base.json", text))
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, `"base.json"`) {
			t.Errorf("%s: in a base refused as %q", text, msg)
		}
	}
}

// TestALineCommentEndsWhereTscEndsIt: U+2028 and U+2029 end a line to tsc, so what follows one is read.
func TestALineCommentEndsWhereTscEndsIt(t *testing.T) {
	for _, end := range []string{"\u2028", "\u2029"} {
		_, err := configRead(t, "{ // c"+end+"\"extends\":\"/etc/base.json\"\n}", 0)
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "absolute") {
			t.Errorf("%q: refused as %q", end, msg)
		}
	}
}

// TestAPackageNameThatClimbsIsRefused: tsc joins the name to node_modules and reads what the joined path names.
func TestAPackageNameThatClimbsIsRefused(t *testing.T) {
	for _, to := range []string{`pkg/../../base.json`, `@a/b\\..\\..\\..\\base.json`, `pkg/..`} {
		err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", `{"extends":"`+to+`"}`)})
		refusal(t, err, "/config/0/data/text")
		_, err = configRead(t, `{"extends":"`+to+`"}`, 0)
		refusal(t, err, "/config/0/data/text")
	}
}

// TestARunRefusesWhatItCannotRead: tsc reads past blanks JSON does not have, and takes a tab in a string, so a text the
// plugin cannot read may be one tsc follows without a word.
func TestARunRefusesWhatItCannotRead(t *testing.T) {
	for name, text := range map[string]string{
		"a no-break space":  "{\u00a0\"extends\":\"/etc/base.json\"}",
		"a form feed":       "{\f\"extends\":\"/etc/base.json\"}",
		"a tab in a string": "{\"a\":\"\t\",\"extends\":\"/etc/base.json\"}",
	} {
		err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)})
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, `"tsconfig.json"`) {
			t.Errorf("%s: refused as %q", name, msg)
		}
	}
}
