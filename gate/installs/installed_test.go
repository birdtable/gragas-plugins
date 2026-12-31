package installs

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// gragas learns the version of an npm tool from where pnpm puts it, and only
// where the manifest names that place. These hold the three members, over every
// plugin whose install line starts with npm: the first package of the line is
// the tool's.

// npmTools is how many plugins install their tool by npm. A walk that found
// fewer would pass over the rest in silence.
const npmTools = 15

func TestEveryNpmPluginSaysWherePnpmPutsItsTool(t *testing.T) {
	t.Parallel()
	seen := 0
	files, err := filepath.Glob(filepath.Join(root, "plugins", "*", "*", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range files {
		plugin := filepath.Base(filepath.Dir(filepath.Dir(path)))
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Needs         []string `json:"needs"`
			InstalledAt   []string `json:"installed_at"`
			InstalledLink string   `json:"installed_link"`
			VersionEndsAt string   `json:"version_ends_at"`
			Wiring        struct {
				Install []string `json:"install"`
			} `json:"wiring"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", filepath.ToSlash(path), err)
		}
		name := toolPackage(m.Wiring.Install)
		if name == "" {
			continue
		}
		seen++
		link := "node_modules/" + name
		at := "node_modules/.pnpm/" + strings.ReplaceAll(name, "/", "+") + "@{version}/" + link
		if !slices.Equal(m.InstalledAt, []string{at}) || m.InstalledLink != link || m.VersionEndsAt != "_" {
			t.Errorf("%s: installed_at %q, installed_link %q, version_ends_at %q, want %q, %q and \"_\"",
				plugin, m.InstalledAt, m.InstalledLink, m.VersionEndsAt, at, link)
		}
		for _, feature := range []string{"installed-at", "installed-link", "version-ends-at"} {
			if !slices.Contains(m.Needs, feature) {
				t.Errorf("%s: needs does not hold %q, without which gragas refuses the member", plugin, feature)
			}
		}
	}
	if seen != npmTools {
		t.Errorf("%d plugins install their tool by npm, want %d", seen, npmTools)
	}
}

// toolPackage is the first package an npm install line names, without its version.
func toolPackage(install []string) string {
	if len(install) < 2 || install[0] != "npm" || install[1] != "install" {
		return ""
	}
	for _, word := range install[2:] {
		if strings.HasPrefix(word, "-") {
			continue
		}
		if i := strings.LastIndex(word, "@"); i > 0 {
			return word[:i]
		}
		return word
	}
	return ""
}
