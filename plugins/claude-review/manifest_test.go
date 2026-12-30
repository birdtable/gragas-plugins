package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

type manifest struct {
	Wasm    string
	Harness struct {
		Folder, Index string
		Pattern       any `json:"file_pattern"`
		Hook          any
	}
}

func wrong(m manifest, readme string, wasm []byte) string {
	// the line the README says to add takes in the file gragas writes.
	if !strings.Contains(readme, "\n```\n@"+m.Harness.Folder+"/"+m.Harness.Index+"\n```\n") {
		return "line"
	}
	// with a file_pattern or a hook gragas writes rule files, not the review file.
	if m.Harness.Pattern != nil || m.Harness.Hook != nil {
		return "rules"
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
	raw, readme, wasm := read("1.0.0/plugin.json"), read("README.md"), read("1.0.0/plugin.wasm")
	for _, c := range []struct{ old, new, want string }{
		{"", "", ""},
		{`"SKILL.md"`, `"REVIEW.md"`, "line"},
		{`"index":`, `"hook": {}, "index":`, "rules"},
		{`"index":`, `"file_pattern": {}, "index":`, "rules"},
		{`"sha256:`, `"sha256:0`, "wasm"},
	} {
		var m manifest
		if err := json.Unmarshal([]byte(strings.Replace(string(raw), c.old, c.new, 1)), &m); err != nil {
			t.Fatal(err)
		}
		if got := wrong(m, string(readme), wasm); got != c.want {
			t.Errorf("%q for %q: got %q, want %q", c.new, c.old, got, c.want)
		}
	}
}
