package main

import (
	"encoding/json"
	"os"
	"slices"
	"testing"
)

// TestConfigFilesAreTheNamesOasdiffLooksFor: oasdiff 1.45.0 looks for .oasdiff and then oasdiff, each with viper's
// extensions in viper's order. The severity levels file is none of them: oasdiff takes it only by --severity-levels.
func TestConfigFilesAreTheNamesOasdiffLooksFor(t *testing.T) {
	data, err := os.ReadFile("5.0.0/plugin.json")
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Config struct {
			Files []string `json:"files"`
		} `json:"config"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, stem := range []string{".oasdiff", "oasdiff"} {
		for _, ext := range []string{"json", "toml", "yaml", "yml", "properties", "props", "prop", "hcl", "tfvars", "dotenv", "env", "ini"} {
			want = append(want, stem+"."+ext)
		}
	}
	if !slices.Equal(m.Config.Files, want) {
		t.Fatalf("config.files is %v, want %v", m.Config.Files, want)
	}
}
