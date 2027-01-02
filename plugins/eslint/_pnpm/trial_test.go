package pnpmcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// TestTrialBansOfTwoPlacesLint: ESLint lints a file that two places with trial bans hold, by the file the build
// writes for them. The control gives each place its own plugin object, which ESLint refuses. Risk: a project where
// ESLint lints no file.
func TestTrialBansOfTwoPlacesLint(t *testing.T) {
	answer, err := os.ReadFile(filepath.Join("..", "5.2.1", "testdata", "cases", "129-build-trial-bans-in-two-places", "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(answer, &resp); err != nil || len(resp.Ok.Files) == 0 {
		t.Fatalf("the case's response has no file: %v: %s", err, answer)
	}
	built := resp.Ok.Files[0].Text
	project, home := testkit.TempDir(t), testkit.TempDir(t)
	put := func(name, text string) {
		path := filepath.Join(project, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{".npmrc", "package.json", "pnpm-lock.yaml"} {
		b, err := os.ReadFile(filepath.Join("fixture", name))
		if err != nil {
			t.Fatal(err)
		}
		put(name, string(b))
	}
	put("eslint.config.mjs", built)
	put("src/preview/a.js", "import \"moment\";\nimport \"dayjs\";\nimport \"lodash\";\n")
	if code, out := pnpm(t, project, home, "install", "--frozen-lockfile"); code != 0 {
		t.Fatalf("pnpm install --frozen-lockfile exited %d:\n%s", code, out)
	}
	code, out := pnpm(t, project, home, "exec", "eslint", "src/preview/a.js")
	if code != 1 {
		t.Fatalf("eslint exited %d, and wants 1:\n%s", code, out)
	}
	for _, mark := range []string{"[js.lodash/lodash]", "[js.moment/moment]", "[preview.dayjs/dayjs]"} {
		if !strings.Contains(out, mark) {
			t.Errorf("eslint does not report %s:\n%s", mark, out)
		}
	}
	apart := strings.ReplaceAll(built, `"trial-bans": trialBans`, `"trial-bans": { ...trialBans }`)
	if apart == built {
		t.Fatal("the control changed nothing")
	}
	put("eslint.config.mjs", apart)
	if code, out := pnpm(t, project, home, "exec", "eslint", "src/preview/a.js"); code != 2 || !strings.Contains(out, "Cannot redefine plugin") {
		t.Fatalf("the control exited %d, and wants 2 with the plugin redefined:\n%s", code, out)
	}
}
