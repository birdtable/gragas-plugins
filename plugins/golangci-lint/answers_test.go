package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGolangciLintAnswers holds what the manifest answers for golangci-lint: it cannot extend, so it places
// golangci.yml and the setting is `run --config <the placed file>`. Risk: an extends flag with no import line, or a
// setting that names a file nothing places.
func TestGolangciLintAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nextends: false\n",
		"\nplace: [golangci.yml]\nsetting:\n  file: golangci.yml\n  argv: [run, --config, \"{file}\"]\n",
		"github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plugin.yaml does not hold %q", want)
		}
	}
}
