package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
)

type manifest struct {
	Wasm    string
	Harness struct {
		Hook struct {
			Event string
			Argv  []string
		}
	}
}

// line is the command the hook runs, as the README prints it.
const line = "gragas query rules-for-files --hook --file-at tool_input.file_path " +
	"--answer-at hookSpecificOutput.additionalContext " +
	"--answer-with hookSpecificOutput.hookEventName=PreToolUse --size-guard 1200"

// longest is a length the text of an answer stays under when its rules fit the guard. The tool's limit counts the text
// as it parses it, not its JSON. A token is four characters, and twice that leaves room for what gragas puts around
// the rules.
func longest(guard int) int { return 2 * 4 * guard }

func wrong(m manifest, wasm []byte) string {
	argv := slices.Clone(m.Harness.Hook.Argv)
	if i := slices.Index(argv, "{query}"); i >= 0 {
		argv[i] = "rules-for-files"
	}
	if strings.Join(argv, " ") != line {
		return "line"
	}
	if !slices.Contains(argv, "hookSpecificOutput.hookEventName="+m.Harness.Hook.Event) {
		return "event"
	}
	guard, err := strconv.Atoi(argv[len(argv)-1])
	if err != nil || longest(guard) >= 10000 {
		return "guard"
	}
	if m.Wasm != fmt.Sprintf("sha256:%x", sha256.Sum256(wasm)) {
		return "wasm"
	}
	return ""
}

func TestTheManifestSaysWhatTheReadmeSays(t *testing.T) {
	read := func(name string) []byte {
		b, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	raw, wasm := read("1.0.0/manifest.json"), read("1.0.0/plugin.wasm")
	if !strings.Contains(string(read("README.md")), line) {
		t.Error("the README does not print the hook's command")
	}
	for _, c := range []struct{ old, new, want string }{
		{"", "", ""},
		{`"--hook",`, ``, "line"},
		{`"event": "PreToolUse"`, `"event": "PostToolUse"`, "event"},
		{`"1200"`, `"2000"`, "line"},
		{`"sha256:`, `"sha256:0`, "wasm"},
	} {
		var m manifest
		if err := json.Unmarshal([]byte(strings.Replace(string(raw), c.old, c.new, 1)), &m); err != nil {
			t.Fatal(err)
		}
		if got := wrong(m, wasm); got != c.want {
			t.Errorf("%q for %q: got %q, want %q", c.new, c.old, got, c.want)
		}
	}
	if longest(2000) < 10000 {
		t.Error("a guard of 2000 would pass the bound")
	}
}
