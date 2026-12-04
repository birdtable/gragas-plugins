package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	toml "github.com/pelletier/go-toml/v2"
	"github.com/zricethezav/gitleaks/v8/config"
)

// defaultsFile is default-rules.txt as it must be: a comment naming the file it is read from and its digest, then the
// ids of that file's rules, one a line, in its order.
func defaultsFile(t *testing.T) string {
	t.Helper()
	var doc struct {
		Rules []struct {
			ID string `toml:"id"`
		} `toml:"rules"`
	}
	if err := toml.Unmarshal([]byte(config.DefaultConfig), &doc); err != nil {
		t.Fatalf("gitleaks's default config is not TOML: %v", err)
	}
	var b strings.Builder
	b.WriteString("# The ids of the rules of gitleaks 8.30.1's default config, config/gitleaks.toml (sha256 " + defaultsDigest + "),\n")
	b.WriteString("# in its order. Written by `go test -run TestDefaultRules -update` from the module's config.DefaultConfig.\n")
	for _, r := range doc.Rules {
		b.WriteString(r.ID + "\n")
	}
	return b.String()
}

// TestDefaultRules holds default-rules.txt to the default config the pinned gitleaks module compiles in: the config's
// digest is defaultsDigest, and the list is that config's rule ids. A new gitleaks release is a new digest, a new
// list (-update writes it) and a new tool version range.
func TestDefaultRules(t *testing.T) {
	sum := sha256.Sum256([]byte(config.DefaultConfig))
	if got := hex.EncodeToString(sum[:]); got != defaultsDigest {
		t.Fatalf("gitleaks's default config is sha256 %s, and defaults.go names %s: the module in go.mod is not the release the list was read from", got, defaultsDigest)
	}
	want := defaultsFile(t)
	if *update {
		if err := os.WriteFile("default-rules.txt", []byte(want), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	if defaultsText != want {
		t.Fatalf("default-rules.txt is not the default config's rules: run go test -run TestDefaultRules -update and read the diff")
	}
	ids := defaultRules()
	seen := map[string]bool{}
	for _, id := range ids {
		if id == "" || seen[id] {
			t.Fatalf("the default rule id %q is empty or given twice", id)
		}
		seen[id] = true
	}
	if len(ids) == 0 {
		t.Fatal("no default rule")
	}
}
