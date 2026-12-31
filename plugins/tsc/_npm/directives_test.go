package npmcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// TestTheLockedTypeScriptSilencesTheListedLines holds testdata/directives/expected.json to the locked TypeScript: each
// file's errors with its directives spoiled, and those of them that are gone with its directives whole. The plugin's
// comments are held to the same file.
func TestTheLockedTypeScriptSilencesTheListedLines(t *testing.T) {
	tool, home := t.TempDir(), t.TempDir()
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "eslint", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	bin := filepath.Join(tool, "node_modules", "typescript", "bin", "tsc")
	from := filepath.Join("..", "testdata", "directives")
	var expected map[string]struct{ Errors, Silenced []int }
	data, err := os.ReadFile(filepath.Join(from, "expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	if len(expected) == 0 {
		t.Fatal("expected.json names no file")
	}
	errorLine := regexp.MustCompile(`\((\d+),\d+\): error TS2322:`)
	for name, want := range expected {
		src, err := os.ReadFile(filepath.Join(from, name))
		if err != nil {
			t.Fatal(err)
		}
		lines := func(text string) []int {
			dir := t.TempDir()
			write(t, filepath.Join(dir, name), text)
			_, out := run(t, dir, home, "node", bin, "--noEmit", "--strict", "--pretty", "false", "--jsx", "preserve", "--ignoreConfig", name)
			var found []int
			for _, m := range errorLine.FindAllStringSubmatch(out, -1) {
				n, err := strconv.Atoi(m[1])
				if err != nil {
					t.Fatal(err)
				}
				found = append(found, n)
			}
			slices.Sort(found)
			return slices.Compact(found)
		}
		all := lines(strings.NewReplacer("@ts-", "@xx-", "@TS-", "@XX-", "@\x00t\x00s\x00-\x00", "@\x00x\x00x\x00-\x00").Replace(string(src)))
		left := lines(string(src))
		silenced := slices.DeleteFunc(slices.Clone(all), func(n int) bool { return slices.Contains(left, n) })
		if !slices.Equal(all, want.Errors) || !slices.Equal(silenced, want.Silenced) {
			t.Errorf("%s: errors %v silenced %v, expected.json says %v and %v", name, all, silenced, want.Errors, want.Silenced)
		}
	}
}
