package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestEslintAnswers holds what the manifest answers for eslint: it extends the installed package's preset, says where
// the installed build and its version are, and prints the install line. Risk: a bundle whose wiring names another
// file, leaving the project's config extending nothing.
func TestEslintAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nextends: true\n",
		"\nwiring:\n  import:\n    at: /extends\n    form: list\n    target: \"{build}/presets/eslint/eslint.config.js\"\n",
		"\n  install: [npm, install, --save-dev, --save-exact, --legacy-peer-deps, eslint@10.16.0,",
		"\nlocate:\n  manifest: package.json\n  name: /name\n  version: /version\n",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plugin.yaml does not hold %q", want)
		}
	}
}
