package pnpmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"testing"
)

// TestESLintLooksForTheConfigsInTheManifestsOrder: of two configs in one folder gragas and the plugin take the first of
// the manifest's config.files, which is the one ESLint reads only while its own list is in that order.
func TestESLintLooksForTheConfigsInTheManifestsOrder(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "5.2.2", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Config struct {
			Files []string `json:"files"`
		} `json:"config"`
	}
	if err := json.Unmarshal(b, &manifest); err != nil {
		t.Fatal(err)
	}
	project, home := t.TempDir(), t.TempDir()
	if err := os.CopyFS(project, os.DirFS("matrix")); err != nil {
		t.Fatal(err)
	}
	install := exec.Command("npm", "ci", "--ignore-scripts", "--legacy-peer-deps", "--no-audit", "--no-fund")
	install.Dir = project
	install.Env = childEnv("HOME="+home, "USERPROFILE="+home, "NODE_AUTH_TOKEN=", "npm_config_cache="+filepath.Join(home, "cache"))
	if out, err := install.CombinedOutput(); err != nil {
		t.Fatalf("npm ci: %v\n%s", err, out)
	}
	loader, err := os.ReadFile(filepath.Join(project, "node_modules", "eslint", "lib", "config", "config-loader.js"))
	if err != nil {
		t.Fatal(err)
	}
	list := regexp.MustCompile(`const FLAT_CONFIG_FILENAMES = \[([^\]]*)\]`).FindSubmatch(loader)
	if list == nil {
		t.Fatal("ESLint's list of config names is not where it was")
	}
	var names []string
	for _, m := range regexp.MustCompile(`"([^"]+)"`).FindAllSubmatch(list[1], -1) {
		names = append(names, string(m[1]))
	}
	if !slices.Equal(names, manifest.Config.Files) {
		t.Errorf("ESLint looks for %v, the manifest names %v", names, manifest.Config.Files)
	}
}
