package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The ruleset the plan places when the project names none, so the run always names its ruleset and spectral never looks
// one up in the folder it runs in.
const (
	defaultName = ".spectral.yaml"
	defaultText = "# Placed by the plugin: the project names no spectral ruleset, so the run reads spectral:oas.\n" +
		"extends: spectral:oas\n"
)

// The one ruleset another may extend here, and the codes spectral reports that are no rule of any ruleset. parse refuses
// what would lower one of them.
const (
	oas          = "spectral:oas"
	parser       = "parser"
	invalidRef   = "invalid-ref"
	unrecognized = "unrecognized-format"
)

var always = map[string]int{parser: 0, invalidRef: 0, unrecognized: 1}

// core are the functions of @stoplight/spectral-functions, the only ones a declared rule may call: the run places no
// file of functions.
var core = []string{"alphabetical", "casing", "defined", "enumeration", "falsy", "length", "or", "pattern", "schema",
	"truthy", "undefined", "unreferencedReusableObject", "xor"}

// coreOnly refuses a declared rule whose then, one step or a list of them, calls anything but a core function, or holds
// no step at all.
func coreOnly(then any) error {
	steps, list := then.([]any)
	if !list {
		steps = []any{then}
	}
	for _, s := range steps {
		step, _ := s.(map[string]any)
		if name, _ := step["function"].(string); !slices.Contains(core, name) {
			return fmt.Errorf("has a then that calls no core function of Spectral (%s)", strings.Join(core, ", "))
		}
	}
	if len(steps) == 0 {
		return fmt.Errorf("has a then with no step, so it finds nothing")
	}
	return nil
}

// rule is a rule of a ruleset as spectral would hold it: 0 error, 1 warn, 2 info, 3 hint. value is the definition of a
// rule the ruleset declares itself, without its severity.
type rule struct {
	on       bool
	severity int
	value    map[string]any
}

// settings is what the plugin reads of a ruleset. name is its path in the scratch folder; text is placed there when the
// project named none.
type settings struct {
	name, text string
	rules      map[string]rule
}

var severities = map[string]int{"error": 0, "warn": 1, "info": 2, "hint": 3, "off": -1}

// severityOf reads a severity as a ruleset writes it.
func severityOf(v any) (int, bool) {
	switch v := v.(type) {
	case string:
		n, ok := severities[v]
		return n, ok
	case int:
		return v, v >= -1 && v <= 3
	}
	return 0, false
}

// readConfig finds the ruleset of the request and reads it. It reads one data ruleset that extends at most spectral:oas:
// the run places no other file, and a ruleset in JavaScript cannot be read without running it.
func readConfig(config []wire.Config) (settings, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	s := settings{name: defaultName, text: defaultText}
	data := defaultText
	if len(config) > 0 {
		if len(config) > 1 {
			return settings{}, plugin.Refusedf("/config/1/path", "the plugin serves one ruleset, and %s is a second beside %s", config[1].Path, config[0].Path)
		}
		c := config[0]
		switch ext := path.Ext(c.Path); {
		case ext != ".yaml" && ext != ".yml" && ext != ".json":
			return settings{}, plugin.Refusedf("/config/0/path", "the plugin reads a YAML or JSON ruleset, and %s is not one", c.Path)
		case c.Data == nil:
			return settings{}, plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
		}
		if strings.EqualFold(c.Path, guardName) || strings.EqualFold(c.Path, guardDocName) {
			return settings{}, plugin.Refusedf("/config/0/path", "%s is the name of a file the plugin places for itself: rename the config", c.Path)
		}
		if strings.ContainsAny(c.Path, "{}") {
			return settings{}, plugin.Refusedf("/config/0/path", "%s holds a brace, which the run's argument cannot carry: rename the config", c.Path)
		}
		s.name, s.text, data = c.Path, "", c.Data.Text()
	}
	read := readYAML
	if path.Ext(s.name) == ".json" {
		read = readJSON
	}
	doc, err := read(data)
	var rules map[string]rule
	if err == nil {
		rules, err = build(doc)
	}
	if err != nil {
		return settings{}, plugin.Refusedf("/config/0/data", "%s: %v", s.name, err)
	}
	s.rules = rules
	return s, nil
}

// parse is the rules of a YAML ruleset.
func parse(data string) (map[string]rule, error) {
	doc, err := readYAML(data)
	if err != nil {
		return nil, err
	}
	return build(doc)
}

// build is the rules of a ruleset: those of spectral:oas as it extends them, then its own rules over them.
func build(doc map[string]any) (map[string]rule, error) {
	for _, k := range slices.Sorted(maps.Keys(doc)) {
		switch k {
		case "extends", "rules", "aliases", "description", "documentationUrl", "parserOptions":
		default:
			// formats among them: spectral gives it to each declared rule that has none, so one can skip every document.
			return nil, fmt.Errorf("it holds %q, and the plugin serves extends, rules, aliases, description, documentationUrl and parserOptions", k)
		}
	}
	if o, ok := doc["parserOptions"]; ok {
		if err := parserOptions(o); err != nil {
			return nil, err
		}
	}
	out := map[string]rule{}
	if e, ok := doc["extends"]; ok {
		mode, err := extends(e)
		if err != nil {
			return nil, err
		}
		for name, b := range oasRules {
			out[name] = rule{on: mode == "all" || (mode == "recommended" && b.recommended), severity: b.severity}
		}
	}
	own, ok := doc["rules"].(map[string]any)
	if !ok && doc["rules"] != nil {
		return nil, fmt.Errorf("rules is not a mapping")
	}
	for _, name := range slices.Sorted(maps.Keys(own)) {
		r, err := merge(out, name, own[name])
		if err != nil {
			return nil, fmt.Errorf("rule %q %v", name, err)
		}
		out[name] = r
	}
	return out, nil
}

// parserOptions refuses a severity under error: spectral gives these to parser results, and drops one that is off.
func parserOptions(v any) error {
	options, ok := v.(map[string]any)
	if !ok {
		return fmt.Errorf("parserOptions is not a mapping")
	}
	for _, k := range slices.Sorted(maps.Keys(options)) {
		if k != "duplicateKeys" && k != "incompatibleValues" {
			return fmt.Errorf("parserOptions holds %q, and the plugin serves duplicateKeys and incompatibleValues", k)
		}
		if n, ok := severityOf(options[k]); !ok || n != severities["error"] {
			return fmt.Errorf("parserOptions.%s is not error, the severity the %s entry says", k, parser)
		}
	}
	return nil
}

// extends is the mode spectral:oas is extended with. It is spectral:oas, a list of it, or a list holding the pair of it
// and a mode.
func extends(e any) (string, error) {
	other := fmt.Errorf("extends is not %s alone: the run places no other ruleset", oas)
	if list, ok := e.([]any); ok {
		if len(list) != 1 {
			return "", other
		}
		e = list[0]
		if pair, ok := e.([]any); ok {
			if len(pair) != 2 || pair[0] != oas {
				return "", other
			}
			switch pair[1] {
			case "recommended", "all", "off":
				return pair[1].(string), nil
			}
			return "", fmt.Errorf("extends %s with a mode that is not recommended, all or off", oas)
		}
	}
	if e != oas {
		return "", other
	}
	return "recommended", nil
}

// merge is one entry of rules over what was extended, as spectral merges it.
func merge(have map[string]rule, name string, v any) (rule, error) {
	r, exists := have[name]
	if _, reserved := always[name]; reserved {
		return r, fmt.Errorf("has the name of a code spectral reports itself")
	}
	def, declares := v.(map[string]any)
	if !declares {
		if !exists {
			return r, fmt.Errorf("is set, and is no rule of %s as extended here", oas)
		}
		if on, ok := v.(bool); ok {
			r.on = on
			return r, nil
		}
		n, ok := severityOf(v)
		if !ok {
			return r, fmt.Errorf("has a value that is no severity")
		}
		r.on, r.severity = n >= 0, n
		if n < 0 {
			r.severity = 0
		}
		return r, nil
	}
	if !exists {
		if _, ok := oasRules[name]; ok {
			return r, fmt.Errorf("has the name of a rule of %s, which is not declared anew", oas)
		}
		if formats, ok := def["formats"].([]any); ok && len(formats) == 0 {
			return r, fmt.Errorf("has an empty formats, so it reads no document")
		}
		if def["given"] == nil || def["then"] == nil {
			return r, fmt.Errorf("is no rule of %s, and declares no given and then", oas)
		}
		if err := coreOnly(def["then"]); err != nil {
			return r, err
		}
		r = rule{on: def["recommended"] != false, severity: severities["warn"]}
		r.value = maps.Clone(def)
		delete(r.value, "severity")
	} else {
		// Spectral puts every key over the rule, so any but severity can leave it finding nothing.
		for _, k := range slices.Sorted(maps.Keys(def)) {
			if k != "severity" {
				return r, fmt.Errorf("is a rule of %s, and sets %s: only its severity can be set", oas, k)
			}
		}
		r.on = true
	}
	if s, ok := def["severity"]; ok {
		n, ok := severityOf(s)
		if !ok {
			return r, fmt.Errorf("has a severity spectral does not know")
		}
		r.severity = n
		if n < 0 {
			r.on, r.severity = false, 0
		}
	}
	return r, nil
}

// holdsFormat is whether a ruleset holds a format, which alone makes spectral report unrecognized-format: spectral:oas
// holds its own however it is extended, and a declared rule may name some.
func holdsFormat(rules map[string]rule) bool {
	for _, r := range rules {
		// A rule with no definition of its own is one of spectral:oas.
		if formats, _ := r.value["formats"].([]any); r.value == nil || len(formats) > 0 {
			return true
		}
	}
	return false
}

// readsAny is whether a rule that names no format is on: such a rule reads a document of any format.
func readsAny(rules map[string]rule) bool {
	for _, r := range rules {
		if r.on && r.value != nil && r.value["formats"] == nil {
			return true
		}
	}
	return false
}

// value is a definition as the wire carries it.
func value(def map[string]any) (wire.Value, error) {
	if def == nil {
		return nil, nil
	}
	b, err := json.Marshal(def)
	if err != nil {
		return nil, fmt.Errorf("a definition that is no JSON: %v", strings.TrimPrefix(err.Error(), "json: "))
	}
	return wire.Value(b), nil
}
