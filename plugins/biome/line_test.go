package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestTheRunLineHoldsTheSettingsWords: gragas looks in CI for the run line only where it holds the setting's words,
// and reads the tool's rules from the file the setting names, which is the config and not the script.
func TestTheRunLineHoldsTheSettingsWords(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("1.0.0", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Setting struct {
			File string
			Argv []string
		}
		Wiring struct {
			RunLine string `json:"run_line"`
		}
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	words := strings.ReplaceAll(strings.Join(m.Setting.Argv, " "), "{file}", ".gragas/presets/biome/"+m.Setting.File)
	if want := "node .gragas/presets/biome/" + scriptName + " " + words; m.Setting.File != configName || m.Wiring.RunLine != want {
		t.Errorf("setting %q, run line %q, want %q and %q", m.Setting.File, m.Wiring.RunLine, configName, want)
	}
}
