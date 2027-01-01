package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// settings is what the plugin reads of the project's markdownlint config: the rules object with its extends
// followed, and the file the run has to name. file is "" when the tool finds the main config by its name in the
// folder it runs in, and when there is no config.
type settings struct {
	rules *object
	file  string
	// unlisted is why the rules object is not the whole of what the tool runs: the config extends the built file, which
	// was not given: the plan reads it, and entries lays the config over it.
	unlisted error
	// names is every config path, which no fixture may take.
	names []string
}

// discovered is the config names markdownlint-cli2 reads by itself in the folder it runs in: the first cli2Names are
// its own, the others hold a rules object alone.
const cli2Names = 4

var discovered = []string{
	".markdownlint-cli2.jsonc", ".markdownlint-cli2.yaml", ".markdownlint-cli2.cjs", ".markdownlint-cli2.mjs",
	".markdownlint.jsonc", ".markdownlint.json", ".markdownlint.yaml", ".markdownlint.yml", ".markdownlint.cjs",
	".markdownlint.mjs",
}

// The plugin reads a config by an allowlist. Of a markdownlint-cli2 0.24.0 file, "config" is carried as the entries,
// neutralOptions cannot weaken the check, and every other option is refused: refusedOptions say why, and one in
// neither list, one a later version adds among them, is refused by name. Of a rules object, a key is "default",
// "extends", "$schema" or a rule's number, name or tag.

// neutralOptions are the options that cannot make the check pass what it would fail, and why each cannot.
var neutralOptions = map[string]string{
	"$schema":        "it is for editors",
	"gitignore":      "it filters files found by patterns, and the run names each file",
	"noBanner":       "it only styles the output",
	"noInlineConfig": "it can only stop a file's comments from turning rules off",
	"showFound":      "it only adds to the output",
}

// refusedOptions are the options the plugin does not serve, and why.
var refusedOptions = map[string]string{
	"customRules":       "a custom rule is code the plugin cannot list as an entry",
	"fix":               "it rewrites the files under check, so the run would report only what is left",
	"frontMatter":       "it chooses text that no rule reads",
	"globs":             "a pattern that starts with ! takes files out of the run",
	"ignores":           "it takes files out of the check",
	"markdownItPlugins": "a parser plugin is code that changes what the rules read",
	"modulePaths":       "it names folders code is loaded from",
	"noProgress":        "it takes away the count of files linted, which the run is held to",
	"outputFormatters":  "it replaces the JSON report the plugin reads",
	"overrides":         "it changes the rules file by file, and the entries are one setting for every file",
}

// refuseUnknownRules refuses a key of a rules object that names no rule.
func refuseUnknownRules(rules *object, data string) error {
	_, aliases := ruleTable()
	for _, k := range rules.keys {
		if k == "extends" || k == "$schema" || strings.EqualFold(k, "default") || aliases[strings.ToUpper(k)] != nil {
			continue
		}
		return plugin.Refusedf(data, "%s is no rule of markdownlint 0.42.0 the plugin knows, so it cannot tell what it does to the check", k)
	}
	return nil
}

// parsed is one config file: its rules object and what it extends.
type parsed struct {
	path    string
	rules   *object
	extends string
}

// readConfig reads the request's config: none, one data file, or a data file and the one rules file it extends.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{rules: newObject()}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) > 2 {
		return s, plugin.Refusedf("/config/2/path", "the plugin reads one config and the one file it extends, and %s is a third", config[2].Path)
	}
	read := make([]parsed, len(config))
	for i, c := range config {
		p, err := parseConfig(c, i, "")
		if err != nil {
			return s, err
		}
		read[i] = p
		s.names = append(s.names, p.path)
	}
	if len(read) == 0 {
		return s, nil
	}
	main := 0
	if len(read) == 2 {
		main = -1
		for i := range read {
			if read[i].extends != "" && path.Join(path.Dir(read[i].path), read[i].extends) == read[1-i].path {
				main = i
			}
		}
		if main < 0 {
			return s, plugin.Refusedf("/config/1/path", "the plugin reads one config, and %s is a second beside %s that neither names by extends", read[1].path, read[0].path)
		}
	}
	// The run's extends reads the file it names as a rules object, so a markdownlint-cli2 file reached that way would
	// lose every rule under its "config" key: one is served only as the main config the tool finds by its name.
	for i, p := range read {
		cli2 := strings.Contains(strings.ToLower(path.Base(p.path)), ".markdownlint-cli2.")
		if cli2 && (i != main || !slices.Contains(discovered, p.path)) {
			return s, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s is a markdownlint-cli2 file the run would read only as a rules object, which drops its rules: the plugin serves one as the main config alone, named .markdownlint-cli2.jsonc or .yaml at the root", p.path)
		}
	}
	// The tool lays a file it finds by itself over the main, or reads it in the main's place, in its own way: such a file
	// is served as the main config alone.
	for i, p := range read {
		if i != main && slices.Contains(discovered, strings.ToLower(p.path)) {
			return s, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s is a second config that markdownlint finds by itself, so the run would not lay it as extends says: give the file that %s extends another name", p.path, read[main].path)
		}
	}
	m := read[main]
	s.rules = m.rules
	if m.extends != "" {
		at := fmt.Sprintf("/config/%d/data", main)
		if len(read) == 1 {
			unheld := plugin.Refusedf(at, "extends names %q, and the project's config set does not hold that file, so its rules would not be read", m.extends)
			if !namesBuilt(m) {
				return s, unheld
			}
			s.unlisted = unheld
			if !slices.Contains(discovered, m.path) {
				s.file = m.path
			}
			return s, nil
		}
		base := read[1-main]
		if base.extends != "" {
			return s, plugin.Refusedf(fmt.Sprintf("/config/%d/data", 1-main), "%s is extended and itself extends another file: the plugin reads one level", base.path)
		}
		merged := newObject()
		for _, o := range []*object{base.rules, m.rules} {
			for _, k := range o.keys {
				if k != "extends" {
					merged.set(k, o.vals[k])
				}
			}
		}
		s.rules = merged
	}
	if !slices.Contains(discovered, m.path) {
		s.file = m.path
	}
	return s, nil
}

// parseConfig reads one config file by its name. folder is the project's, where the paths are from the repository's
// root: a config markdownlint finds by its name may stand there as at the root.
func parseConfig(c wire.Config, i int, folder string) (parsed, error) {
	at := fmt.Sprintf("/config/%d/path", i)
	p := parsed{path: path.Clean(c.Path), rules: newObject()}
	base := strings.ToLower(path.Base(p.path))
	ext := path.Ext(base)
	cli2 := strings.HasSuffix(base, ".markdownlint-cli2.jsonc") || strings.HasSuffix(base, ".markdownlint-cli2.yaml")
	switch {
	case ext == ".cjs" || ext == ".mjs" || ext == ".js":
		return p, plugin.Refusedf(at, "%s is a JavaScript config: the plugin lists rules from data configs (.jsonc, .json, .yaml) and runs no code to find them", c.Path)
	case cli2:
	case strings.HasSuffix(base, ".markdownlint.jsonc"), strings.HasSuffix(base, ".markdownlint.json"),
		strings.HasSuffix(base, ".markdownlint.yaml"), strings.HasSuffix(base, ".markdownlint.yml"):
	default:
		return p, plugin.Refusedf(at, "%s is not a markdownlint config name, which ends in .markdownlint.jsonc, .json, .yaml or .yml, or .markdownlint-cli2.jsonc or .yaml", c.Path)
	}
	if slices.Contains(discovered, path.Base(p.path)) && p.path != path.Join(folder, path.Base(p.path)) && p.path != path.Base(p.path) {
		return p, plugin.Refusedf(at, "%s is below the root: markdownlint would read it for the files beside it alone, and the plugin reads one config for every file", c.Path)
	}
	data := fmt.Sprintf("/config/%d/data", i)
	if c.Data == nil {
		return p, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB), and a markdownlint config is not that long", c.Path)
	}
	read := parseJSONC
	if ext == ".yaml" || ext == ".yml" {
		read = parseYAML
	}
	v, err := read(c.Data.Text())
	if err != nil {
		return p, plugin.Refusedf(data, "the config does not parse, so markdownlint would not load it: %v", err)
	}
	top, ok := v.(*object)
	if !ok {
		return p, plugin.Refusedf(data, "the config is not a mapping")
	}
	if cli2 {
		for _, k := range top.keys {
			if why, refused := refusedOptions[k]; refused {
				return p, plugin.Refusedf(data, "%s is set, and %s", k, why)
			}
			if _, neutral := neutralOptions[k]; !neutral && k != "config" {
				return p, plugin.Refusedf(data, "%s is no option the plugin knows, so it cannot tell what it does to the check", k)
			}
		}
		top, ok = optional(top.vals["config"])
		if !ok {
			return p, plugin.Refusedf(data, "config is not a mapping")
		}
	}
	if err := refuseUnknownRules(top, data); err != nil {
		return p, err
	}
	p.rules = top
	if e, set := top.vals["extends"]; set && e != nil && e != "" {
		name, ok := e.(string)
		if !ok {
			return p, plugin.Refusedf(data, "extends is not text")
		}
		name = strings.ReplaceAll(name, `\`, "/")
		joined := path.Join(path.Dir(p.path), name)
		if strings.HasPrefix(name, "/") || strings.HasPrefix(name, "~") || joined == ".." || strings.HasPrefix(joined, "../") || (len(name) > 1 && name[1] == ':') {
			return p, plugin.Refusedf(data, "extends names %q, and a path must be relative and stay inside the project", name)
		}
		p.extends = name
	}
	return p, nil
}

func optional(v any) (*object, bool) {
	if v == nil {
		return newObject(), true
	}
	o, ok := v.(*object)
	return o, ok
}

// state is one rule as a config leaves it.
type state struct {
	on      bool
	warning bool
	options map[string]any
}

// effective is every rule's state under a rules object, read as markdownlint 0.42.0 reads it: "default" turns every
// rule on or off and may make them warnings; then each key, in order, sets the rules it names by number, name or tag.
func effective(rules *object) map[string]state {
	ids, aliases := ruleTable()
	all := state{on: true}
	for _, k := range rules.keys {
		if strings.EqualFold(k, "default") {
			all.on, all.warning = truthy(rules.vals[k]), rules.vals[k] == "warning"
			break
		}
	}
	out := make(map[string]state, len(ids))
	for _, id := range ids {
		out[id] = all
	}
	for _, k := range rules.keys {
		v := rules.vals[k]
		var s state
		if truthy(v) {
			switch v := v.(type) {
			case *object:
				enabled, set := v.vals["enabled"]
				s.on = !set || truthy(enabled)
				s.warning = v.vals["severity"] == "warning"
				for _, name := range v.keys {
					if name != "enabled" && name != "severity" {
						if s.options == nil {
							s.options = map[string]any{}
						}
						s.options[name] = plain(v.vals[name])
					}
				}
			case []any:
				s.on = true
			default:
				s.on, s.warning = true, v == "warning"
			}
		}
		for _, id := range aliases[strings.ToUpper(k)] {
			out[id] = s
		}
	}
	return out
}

// truthy is JavaScript's reading of a config value as a condition.
func truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case string:
		return v != ""
	case json.Number:
		f, err := v.Float64()
		return err == nil && f != 0
	case int:
		return v != 0
	case float64:
		return v != 0
	}
	return true
}
