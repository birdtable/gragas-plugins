package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestGitleaksAnswers holds what the manifest answers for gitleaks: it says it does not extend (gitleaks 8.30.1 does
// read [extend] path, but resolves a relative path against the working directory, so no answer can name one), and
// prints its install line and suppression comment. Risk: a flipped extends flag with no import line behind it.
func TestGitleaksAnswers(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"\nextends: false\n",
		"\n    - github.com/zricethezav/gitleaks/v8@v8.30.1\n",
		"\nwaive:\n  comment: \"// gitleaks:allow gragas waiver {waiver}\"\n",
	} {
		if !strings.Contains(string(data), want) {
			t.Errorf("plugin.yaml does not hold %q", want)
		}
	}
}
