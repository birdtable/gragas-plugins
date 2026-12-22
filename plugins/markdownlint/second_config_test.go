package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestSecondConfigByItsName holds that a second config the tool finds by itself is refused. Risk: the tool lays such a
// file over the other its own way, or reads it in the other's place, and a rule the entries show on is off in the run.
func TestSecondConfigByItsName(t *testing.T) {
	file := func(path, text string) wire.Config {
		return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
	}
	for name, config := range map[string][]wire.Config{
		"a rules file over the cli2 file": {
			file(".markdownlint-cli2.jsonc", `{"config":{"extends":".markdownlint.jsonc","MD013":true}}`),
			file(".markdownlint.jsonc", `{"MD013":false}`),
		},
		"a rules file read before the main": {
			file(".markdownlint.yaml", "extends: .markdownlint.json\nMD013: true\n"),
			file(".markdownlint.json", `{"MD013":false}`),
		},
		"a root file found beside a main elsewhere": {
			file("lint/x.markdownlint.jsonc", `{"extends":"../.markdownlint.jsonc","MD013":true}`),
			file(".markdownlint.jsonc", `{"MD013":false}`),
		},
	} {
		_, err := readConfig(config)
		if err == nil || !strings.Contains(err.Error(), "finds by itself") {
			t.Errorf("%s: %v", name, err)
		}
	}
}
