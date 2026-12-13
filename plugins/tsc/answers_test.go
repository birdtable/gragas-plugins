package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTscAnswers holds what the manifest answers for tsc: "extends" is the package's preset tsconfig, with the
// installed build found in package.json. Risk: a bundle whose extends target is not the tool's own key.
func TestTscAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nextends: true\n",
		"\nwiring:\n  import:\n    at: /extends\n    form: string\n    target: \"{build}/presets/tsc/tsconfig.json\"\n",
		"\n  install: [npm, install, --save-dev, --save-exact, typescript@6.0.3]\n",
		"\nlocate:\n  manifest: package.json\n  name: /name\n  version: /version\n",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plugin.yaml does not hold %q", want)
		}
	}
}
