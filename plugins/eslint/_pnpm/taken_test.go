package pnpmcheck

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheLineBuildGivesBringsTheBuiltRules: a project as gragas leaves it, the built file placed under .gragas/ and
// the config taking it in by the line, has the finding of a built rule, and has it no more without the line.
func TestTheLineBuildGivesBringsTheBuiltRules(t *testing.T) {
	project, home := t.TempDir(), t.TempDir()
	for _, name := range []string{".npmrc", "package.json", "pnpm-lock.yaml", "bad.js"} {
		b, err := os.ReadFile(filepath.Join("fixture", name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	placed := filepath.Join(project, ".gragas", "presets", "eslint")
	if err := os.MkdirAll(placed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(placed, "eslint.config.mjs"), []byte(presetOfCase(t, "5.2.0", "19-preset")), 0o644); err != nil {
		t.Fatal(err)
	}
	config := func(text string) {
		if err := os.WriteFile(filepath.Join(project, "eslint.config.mjs"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config("import preset from \"./.gragas/presets/eslint/eslint.config.mjs\";\n\nexport default [...preset];\n")
	if code, out := pnpm(t, project, home, "install", "--frozen-lockfile"); code != 0 {
		t.Fatalf("pnpm install --frozen-lockfile exited %d:\n%s", code, out)
	}
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.js"); code != 1 || !strings.Contains(out, "@typescript-eslint/no-array-constructor") {
		t.Fatalf("eslint with the line exited %d, and wants 1 with the rule named:\n%s", code, out)
	}
	config("export default [];\n")
	if code, out := pnpm(t, project, home, "exec", "eslint", "--max-warnings", "0", "bad.js"); code != 0 {
		t.Fatalf("eslint without the line exited %d:\n%s", code, out)
	}
}
