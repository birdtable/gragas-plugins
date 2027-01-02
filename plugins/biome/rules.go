package main

import (
	"bytes"
	"encoding/json"
	"path"
	"regexp"
	"strings"
)

const (
	configName = "rules.json"
	// complexity is the one rule whose number is an entry's value.
	complexity = "complexity/noExcessiveCognitiveComplexity"
	maxOption  = "maxAllowedComplexity"

	off   = "off"
	info  = "info"
	fails = "error"

	// everyFile is the code files the run lints. A nested config of Biome's applies also under --config-path, so each
	// of its names is taken out with "!!", which keeps Biome from reading it and leaves the files beside it in.
	everyFile = "**/*.{js,jsx,mjs,cjs,ts,tsx,mts,cts,vue,svelte,astro}"
	// presetsOut takes gragas's own placed files out: our run script there would be linted under the project's number,
	// and would stand in for code in a project that has none.
	// Only the folder at the project's root: one deeper is the project's code, and would go unlinted without a word.
	presetsOut = "!.gragas/presets/**"
	// maxSize is far above any source file: a file over it is not linted.
	maxSize = 1 << 30
)

var ownConfigs = []string{"biome.json", "biome.jsonc", ".biome.json", ".biome.jsonc"}

// keyed is a rule by its group and name, as Biome's diagnostics name it.
var keyed = regexp.MustCompile(`^[a-z][a-z0-9]*/[a-zA-Z][a-zA-Z0-9]*$`)

// setting is what one rule is set to in one place. The tool writes "off" as a word and any other level as an object.
type setting struct {
	Level   string
	Options json.RawMessage
}

type levelled struct {
	Level   string          `json:"level"`
	Options json.RawMessage `json:"options,omitempty"`
}

func (s setting) MarshalJSON() ([]byte, error) {
	if s.Level == off {
		return json.Marshal(off)
	}
	return json.Marshal(levelled(s))
}

func (s *setting) UnmarshalJSON(data []byte) error {
	var word string
	if json.Unmarshal(data, &word) == nil {
		s.Level = word
		return nil
	}
	var l levelled
	if err := json.Unmarshal(data, &l); err != nil {
		return err
	}
	*s = setting(l)
	return nil
}

// ruleSet is the rules of one place, by group and then by name.
type ruleSet map[string]map[string]setting

func (r ruleSet) set(key string, s setting) {
	group, name := path.Split(key)
	group = strings.TrimSuffix(group, "/")
	if r[group] == nil {
		r[group] = map[string]setting{}
	}
	r[group][name] = s
}

type override struct {
	Includes []string `json:"includes"`
	Linter   struct {
		Rules ruleSet `json:"rules"`
	} `json:"linter"`
}

type switched struct {
	Enabled bool `json:"enabled"`
}

type config struct {
	Formatter switched `json:"formatter"`
	Assist    switched `json:"assist"`
	Files     struct {
		Includes []string `json:"includes"`
		MaxSize  int      `json:"maxSize"`
	} `json:"files"`
	Linter struct {
		Rules struct {
			Preset string `json:"preset"`
		} `json:"rules"`
	} `json:"linter"`
	Overrides []override `json:"overrides"`
}

// text is the built config with these overrides. A map encodes with its keys in order, so one set of rules has one
// text.
func text(overrides []override) (string, error) {
	var c config
	c.Files.Includes = []string{everyFile, presetsOut}
	for _, name := range ownConfigs {
		c.Files.Includes = append(c.Files.Includes, "!!**/"+name)
	}
	c.Files.MaxSize = maxSize
	c.Linter.Rules.Preset = "none"
	c.Overrides = append([]override{}, overrides...)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(c); err != nil {
		return "", err
	}
	return b.String(), nil
}
