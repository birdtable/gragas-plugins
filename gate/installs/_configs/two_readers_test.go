package configs_test

import "testing"

// TestARowThatSaysOneOfTwoReadersHasToGo. Risk: gragas holds its own row of a tool beside a plugin that says where the
// tool's config is, the rules go unchecked, and a case that wants another row, or another tool's, passes.
func TestARowThatSaysOneOfTwoReadersHasToGo(t *testing.T) {
	both := "eslint has a row in the readers table and a plugin that says where its config is, so its rules were not checked: one of the two has to go"
	for name, c := range map[string]struct {
		want outcome
		rows map[string]string
	}{
		"its own row, which also says what is wanted": {refused, map[string]string{"eslint": reasons[refused] + both}},
		"another tool's row":                          {refused, map[string]string{"eslint": reasons[refused], "tsc": both}},
		"a row of no tool":                            {notReady, map[string]string{"eslint": reasons[notReady], "": both}},
	} {
		if err := judge(project{want: c.want}, result{tool: "eslint", notChecked: c.rows}); err == nil {
			t.Errorf("%s: passed", name)
		}
	}
}
