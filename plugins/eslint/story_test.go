package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const storyRule, mainRule = "storybook/default-exports", "storybook/no-uninstalled-addons"

// TestThePresetWritesStorybookForItsOwnFiles: a storybook rule stands on the story files, and the one on addons on the
// main file of .storybook, so a plain module and a unit test get neither.
func TestThePresetWritesStorybookForItsOwnFiles(t *testing.T) {
	text, err := reshape(`export default {"rules":{"`+storyRule+`":["error"],"`+mainRule+`":["error"],"no-var":["error"]}};`, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range strings.Split(text, "\n  {")[1:] {
		for rule, files := range map[string]string{storyRule: `"**/*.stories.@(ts|tsx|js|jsx|mjs|cjs)",
      "**/*.story.@(ts|tsx|js|jsx|mjs|cjs)"
    ]`, mainRule: `".storybook/main.@(js|cjs|mjs|ts)"
    ]`, "no-var": `"` + flatFiles + `"
    ]`} {
			if strings.Contains(block, `"`+rule+`":`) && !strings.Contains(block, files) {
				t.Errorf("%s stands on other files: %s", rule, block)
			}
		}
	}
}

// TestTheReadTakesStorybookFromItsOwnFiles: where the config names storybook, its rules are read from the prints of a
// story file and of the main file, and a plain module's print says nothing of them.
func TestTheReadTakesStorybookFromItsOwnFiles(t *testing.T) {
	config := scoped(t, `import storybook from "eslint-plugin-storybook";`)
	plan := string(answer(t, []byte(`{"body":{"config":`+config+`,"for":"config","have":[],"round":0,"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":3,"features":[],"op":"plan"}`)))
	for _, probe := range []string{"probe.stories.js", "probe.stories.ts", ".storybook/main.js"} {
		if !strings.Contains(plan, `"path":"`+probe+`"`) {
			t.Errorf("no print of %s: %s", probe, plan)
		}
	}
	run := func(rules string) string {
		b, err := json.Marshal(`{"rules":{` + rules + `}}`)
		if err != nil {
			t.Fatal(err)
		}
		return `{"cut":false,"exit":0,"files":[],"kind":"run","round":0,"stderr":{"text":""},"stdout":{"text":` + string(b) + `},"step":0}`
	}
	plain := run(`"no-var":[2]`)
	have := []string{plain, plain, run(`"no-var":[2],"` + storyRule + `":[2]`), run(`"` + storyRule + `":[1]`), run(`"` + mainRule + `":[2]`)}
	out := string(answer(t, []byte(`{"body":{"config":`+config+`,"have":[`+strings.Join(have, ",")+`],"scratch":"/s","target":"source","tool_version":"10.16.0"},"contract":3,"features":[],"op":"entries"}`)))
	var resp struct {
		Ok struct{ Entries []wire.Entry }
	}
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, e := range resp.Ok.Entries {
		got[e.Key] = string(e.Severity)
	}
	if len(got) != 3 || got["no-var"] != "error" || got[storyRule] != "warning" || got[mainRule] != "error" {
		t.Errorf("got %v: %s", got, out)
	}
}
