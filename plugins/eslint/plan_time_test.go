package main

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// madeConfig is a config of the shape and weight of a large project's own: many rules named one by one, long lists of
// bans, and a short front that takes in the built file, as a trial of gragas makes one.
func madeConfig(t testing.TB, blocks, bans int) string {
	t.Helper()
	indented := func(v any) string {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	named := func(prefix string, n int) map[string]string {
		out := map[string]string{}
		for i := range n {
			out[fmt.Sprintf("local/%s-%03d", prefix, i)] = "error"
		}
		return out
	}
	var lists []string
	for block := range blocks {
		banned := []any{"error"}
		for i := range bans {
			banned = append(banned, map[string]string{
				"selector": fmt.Sprintf("CallExpression[callee.name='made%dx%d'][arguments.length>=2]", block, i),
				"message":  fmt.Sprintf("Made ban %d.%d of a made project: use the made primitive in place of this call, as the made catalogue says.", block, i),
			})
		}
		lists = append(lists, indented(map[string]any{
			"files": []string{fmt.Sprintf("src/area%d/**/*.{ts,tsx}", block)},
			"rules": map[string]any{fmt.Sprintf("local/list-made-rule-of-the-project-%03d", block): banned},
		}))
	}
	return `import globals from "globals";
import gragas from "./.gragas/presets/eslint/eslint.config.mjs";

const base = [...gragas, { ignores: ["**/dist/**", "**/coverage/**", "**/.cache/**"] }];
const madeRule = { meta: { schema: false }, create: () => ({}) };
const local = { rules: {} };

const made = [
  { plugins: { local } },
  { languageOptions: { globals: { ...globals.node, ...globals.browser } } },
  { files: ["**/*.{ts,tsx}"], rules: ` + indented(named("every-made-rule-of-the-project", 110)) + ` },
  // storybook: the stories' own rules
  { files: ["**/*.stories.{ts,tsx,js}"], rules: ` + indented(named("stories-made-rule-of-the-project", 10)) + ` },
` + strings.Join(lists, ",\n") + `,
];

export default [...base, ...made];
`
}

// mostReads is how many times over the plan of a config read may lex the text of the config.
const mostReads = 8

// TestThePlanOfALargeMadeConfigReadsItsTextAFewTimes is the first round of a config read of a config of about 91 KB
// that ignores made folders as a whole, as most projects' configs do. It counts the bytes lexed, not seconds: gragas
// interprets the module, and a call has a limit of time.
func TestThePlanOfALargeMadeConfigReadsItsTextAFewTimes(t *testing.T) {
	config := madeConfig(t, 16, 20)
	if len(config) < 80_000 {
		t.Fatalf("the made config is %d bytes, too small to tell", len(config))
	}
	before, start := lexed, time.Now()
	out := scopePlan(t, config, 0)
	reads := float64(lexed-before) / float64(len(config))
	t.Logf("config %d bytes, plan %v, its text lexed %.1f times", len(config), time.Since(start), reads)
	if !strings.Contains(out, `"glob":".gragas/presets/eslint/eslint.config.mjs"`) {
		t.Fatalf("no read of the built file: %s", out)
	}
	if reads > mostReads {
		t.Errorf("the plan lexes the config's text %.1f times over, and may %d times", reads, mostReads)
	}
}
