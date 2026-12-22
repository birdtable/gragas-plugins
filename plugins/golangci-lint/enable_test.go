package main

import (
	"errors"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// withEntry is the preset of errcheck and one more entry of the given key.
func withEntry(t *testing.T, key string) error {
	t.Helper()
	_, err := preset(t,
		wire.PresetEntry{Key: "errcheck", Target: "source", Severity: wire.SeverityError, Rules: []string{"r.0"}},
		wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Rules: []string{"r.1"}},
	)
	return err
}

// TestAnEntryTheToolCannotEnableIsRefusedByName: golangci-lint refuses the whole file for one such name in
// linters.enable.
func TestAnEntryTheToolCannotEnableIsRefusedByName(t *testing.T) {
	for _, key := range []string{
		"gci", "gofmt", "gofumpt", "goimports", "golines", "swaggo", "typecheck", "gosimple", "nosuchlinter",
		"Errcheck", "linters.exclusions.paths", "linters.exclusions.rules",
	} {
		var we *wire.Error
		if err := withEntry(t, key); !errors.As(err, &we) || we.Code != wire.CodeRefused || we.Path != "/entries/1/key" || !strings.Contains(we.Message, key+" is not a linter") {
			t.Errorf("%s: want a refusal by its name at /entries/1/key, got %v", key, err)
		}
	}
	for _, key := range []string{"govet", "gomodguard_v2", "exhaustruct_v5", "nolintlint"} {
		if err := withEntry(t, key); err != nil {
			t.Errorf("%s: a linter is refused: %v", key, err)
		}
	}
}
