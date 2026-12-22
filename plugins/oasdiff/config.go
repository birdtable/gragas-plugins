package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// settings is what the plugin reads of a project's oasdiff config: the severity levels file, when there is one.
type settings struct {
	name, text string
	levels     map[string]string
}

// words are the levels a severity levels file may give a rule.
var words = map[string]string{"err": "err", "ERR": "err", "warn": "warn", "WARN": "warn", "info": "info", "INFO": "info", "none": "none", "NONE": "none"}

// level is the level of a rule under s: err, warn, info or none; "" for a name that is no rule.
func (s settings) level(rule string) string {
	def := ""
	switch {
	case slices.Contains(errorRules, rule):
		def = "err"
	case slices.Contains(warnRules, rule):
		def = "warn"
	case slices.Contains(infoRules, rule):
		def = "info"
	}
	if v, ok := s.levels[rule]; ok {
		return v
	}
	return def
}

func toolConfig(name string) bool {
	ext := path.Ext(name)
	stem := strings.TrimSuffix(path.Base(name), ext)
	return (stem == ".oasdiff" || stem == "oasdiff") && slices.Contains([]string{".json", ".yaml", ".yml", ".toml", ".hcl"}, ext)
}

// readConfig reads the configs of a request: at most one severity levels file (.txt), and oasdiff's own config only
// when it sets nothing. Every key of that file can hide findings or decide what fails, or names a file that does, so
// each is refused by name.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{levels: map[string]string{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d", i)
		if c.Data == nil {
			return settings{}, plugin.Refusedf(at+"/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
		}
		switch {
		case toolConfig(c.Path):
			if ext := path.Ext(c.Path); ext == ".toml" || ext == ".hcl" {
				return settings{}, plugin.Refusedf(at+"/path", "the plugin does not read %s: a key in it can hide findings", c.Path)
			}
			var keys map[string]any
			if err := yaml.Unmarshal([]byte(c.Data.Text()), &keys); err != nil {
				return settings{}, plugin.Refusedf(at+"/data", "%s is not a YAML or JSON mapping", c.Path)
			}
			if len(keys) > 0 {
				return settings{}, plugin.Refusedf(at+"/data", "%s sets %s, which can hide findings or decide what fails: the plugin serves an oasdiff config that sets nothing", c.Path, strings.Join(slices.Sorted(maps.Keys(keys)), ", "))
			}
		case path.Ext(c.Path) != ".txt":
			return settings{}, plugin.Refusedf(at+"/path", "%s is neither a severity levels file (.txt) nor an oasdiff config", c.Path)
		case s.name != "":
			return settings{}, plugin.Refusedf(at+"/path", "oasdiff reads one severity levels file, and %s is a second beside %s", c.Path, s.name)
		default:
			s.name, s.text = c.Path, c.Data.Text()
			if err := s.parse(at); err != nil {
				return settings{}, err
			}
		}
	}
	return s, nil
}

// parse reads the severity levels as oasdiff does: every line is a rule and a level, with no comment and no blank line.
func (s settings) parse(at string) error {
	lines := strings.Split(s.text, "\n")
	if lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	for i, line := range lines {
		f := strings.Fields(line)
		if len(f) != 2 {
			return plugin.Refusedf(at+"/data", "%s line %d is not a rule and a level", s.name, i+1)
		}
		if s.level(f[0]) == "" {
			return plugin.Refusedf(at+"/data", "%s line %d names %q, which is no rule of oasdiff 1.45.0", s.name, i+1, f[0])
		}
		word, ok := words[f[1]]
		if !ok {
			return plugin.Refusedf(at+"/data", "%s line %d gives %q, which is no level", s.name, i+1, f[1])
		}
		s.levels[f[0]] = word
	}
	return nil
}
