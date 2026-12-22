package main

import (
	"strings"
	"testing"
)

// TestPinnedOptions: the option list is read from the TypeScript the plugin installs and whose versions it starts at,
// and every option the adapter gives a direction is on it. Risk: a pin moved without its list, so an option of the new
// TypeScript is refused, or one it dropped is let through.
func TestPinnedOptions(t *testing.T) {
	if !strings.HasPrefix(toolVersions, ">="+pinned+" ") {
		t.Errorf("options.txt is TypeScript %s's, and tool_versions is %q", pinned, toolVersions)
	}
	install := manifest(t)["wiring"].(map[string]any)["install"].([]any)
	if last := install[len(install)-1]; last != "typescript@"+pinned {
		t.Errorf("options.txt is TypeScript %s's, and the install is %v", pinned, last)
	}
	_, directed, _ := strings.Cut(string(adapter), "\nvalues:\n")
	directed, _, _ = strings.Cut(directed, "\nseverities:")
	n := 0
	for _, line := range strings.Split(directed, "\n") {
		_, key, ok := strings.Cut(line, "- {key: ")
		if !ok {
			continue
		}
		key, _, _ = strings.Cut(key, ",")
		n++
		if !known[key] {
			t.Errorf("the adapter gives %q a direction, and options.txt does not name it", key)
		}
	}
	if n == 0 {
		t.Fatal("no directed option read from the adapter")
	}
}
