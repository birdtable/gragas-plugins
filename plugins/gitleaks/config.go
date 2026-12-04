package main

import (
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// defaultName is the config the plan places when the project names none: gitleaks's own name for it, holding only
// defaultText, so the run always names its config and no GITLEAKS_CONFIG in the environment, nor a .gitleaks.toml in
// the folder it scans, is read in its place.
const (
	defaultName = ".gitleaks.toml"
	defaultText = "# Placed by the plugin: the project names no gitleaks config, so the run reads gitleaks's default rules.\n" +
		"[extend]\nuseDefault = true\n"
)

// ignoreName is gitleaks's ignore file, which lifts findings by fingerprint. gitleaks reads it from the folder it scans
// and from the one it runs in, so no config and no fixture may carry the name.
const ignoreName = ".gitleaksignore"

// settings is what the plugin reads of a gitleaks config: whether it extends the default rules, the default rules it
// disables, and its own rules. name is the config's path in the scratch folder; text is placed there when the project
// named no config.
type settings struct {
	name       string
	text       string
	useDefault bool
	disabled   map[string]bool
	rules      []rule
}

// rule is one [[rules]] table of the config: its id, and whether it is reported at all (skipReport, for a rule another
// one requires).
type rule struct {
	id   string
	skip bool
}

// readConfig finds the one TOML config of the request and reads it. No config is gitleaks's default, which the plan
// then places. A path the plan could not place, a second config, a file that is not TOML, an ignore file, and a config
// that reaches beyond its one file are refused.
func readConfig(config []wire.Config) (settings, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	at := -1
	for i, c := range config {
		base := path.Base(c.Path)
		switch {
		case strings.EqualFold(base, ignoreName):
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s is an ignore file, which lifts findings by fingerprint: the plugin serves none, so a run reports what the project's own scan would not", c.Path)
		case !strings.EqualFold(path.Ext(base), ".toml"):
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "gitleaks reads one TOML config, and %s is not one", c.Path)
		case at >= 0:
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "gitleaks reads one config, and %s is a second beside %s", c.Path, config[at].Path)
		}
		at = i
	}
	if at < 0 {
		return settings{name: defaultName, text: defaultText, useDefault: true, disabled: map[string]bool{}}, nil
	}
	c := config[at]
	if c.Data == nil {
		return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", at), "%s came with no bytes (a file over 1 MiB): the plugin reads a config the engine gives it, and a gitleaks config is not that long", c.Path)
	}
	s, err := parse(c.Data.Text(), fmt.Sprintf("/config/%d/data", at))
	s.name = c.Path
	return s, err
}

// parse reads a config's text. gitleaks reads it through viper, which folds every key to lower case at every level, so
// the keys are read folded too, and a key given twice in two cases is refused, since the tool would keep one of them
// and the plugin cannot say which.
func parse(text, at string) (settings, error) {
	s := settings{disabled: map[string]bool{}}
	var doc map[string]any
	if err := toml.Unmarshal([]byte(text), &doc); err != nil {
		return s, plugin.Refusedf(at, "the config is not TOML, so gitleaks would not load it: %s", firstLine(err.Error()))
	}
	top, err := folded(doc, at, "the config")
	if err != nil {
		return s, err
	}
	if v, set := top["extend"]; set {
		if err := s.readExtend(v, at); err != nil {
			return s, err
		}
	}
	if v, set := top["rules"]; set {
		list, ok := v.([]any)
		if !ok {
			return s, plugin.Refusedf(at, "rules is %s, and it is a list of tables ([[rules]])", kind(v))
		}
		for i, e := range list {
			r, err := readRule(e, at, i)
			if err != nil {
				return s, err
			}
			s.rules = append(s.rules, r)
		}
	}
	return s, nil
}

// readExtend reads [extend]. A path or a url names rules in another file, which the plugin never reads: they would
// be entries it cannot list (and gitleaks 8.30 reads no url at all, so those rules are not in a scan either).
func (s *settings) readExtend(v any, at string) error {
	table, ok := v.(map[string]any)
	if !ok {
		return plugin.Refusedf(at, "extend is %s, and it is a table ([extend])", kind(v))
	}
	ext, err := folded(table, at, "[extend]")
	if err != nil {
		return err
	}
	for _, key := range []string{"path", "url"} {
		if v, set := ext[key]; set && v != "" {
			return plugin.Refusedf(at, "[extend] names a %s (%v): the rules of another file are not read by the plugin, so they would not be entries", key, v)
		}
	}
	if v, set := ext["usedefault"]; set {
		b, ok := v.(bool)
		if !ok {
			return plugin.Refusedf(at, "[extend] useDefault is %s, and it is true or false", kind(v))
		}
		s.useDefault = b
	}
	if v, set := ext["disabledrules"]; set {
		ids, err := words(v)
		if err != nil {
			return plugin.Refusedf(at, "[extend] disabledRules is %s, and it is a list of rule ids", kind(v))
		}
		for _, id := range ids {
			s.disabled[id] = true
		}
	}
	return nil
}

// readRule reads one [[rules]] table: its id, which gitleaks requires, and skipReport.
func readRule(v any, at string, i int) (rule, error) {
	table, ok := v.(map[string]any)
	if !ok {
		return rule{}, plugin.Refusedf(at, "rule %d is %s, and a rule is a table", i+1, kind(v))
	}
	fields, err := folded(table, at, fmt.Sprintf("rule %d", i+1))
	if err != nil {
		return rule{}, err
	}
	id, ok := fields["id"].(string)
	if !ok || id == "" {
		return rule{}, plugin.Refusedf(at, "rule %d has no id, and gitleaks refuses a rule without one", i+1)
	}
	r := rule{id: id}
	if v, set := fields["skipreport"]; set {
		b, ok := v.(bool)
		if !ok {
			return rule{}, plugin.Refusedf(at, "rule %s: skipReport is %s, and it is true or false", id, kind(v))
		}
		r.skip = b
	}
	return r, nil
}

// folded is a table's keys in lower case, as viper reads them. Two keys that fold to one name are refused.
func folded(table map[string]any, at, what string) (map[string]any, error) {
	out := make(map[string]any, len(table))
	for _, key := range slices.Sorted(maps.Keys(table)) {
		low := strings.ToLower(key)
		if _, twice := out[low]; twice {
			return nil, plugin.Refusedf(at, "%s sets %s twice, in two cases: gitleaks reads keys in lower case and would keep only one", what, low)
		}
		out[low] = table[key]
	}
	return out, nil
}

// words reads a TOML list of strings.
func words(v any) ([]string, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("%v is not a list", v)
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		s, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("%v is not text", e)
		}
		out = append(out, s)
	}
	return out, nil
}

// kind names a TOML value's type for a refusal, never the value itself: a config may hold a regex of a secret's shape.
func kind(v any) string {
	switch v.(type) {
	case string:
		return "text"
	case bool:
		return "true or false"
	case int64, float64:
		return "a number"
	case []any:
		return "a list"
	case map[string]any:
		return "a table"
	}
	return "another kind of value"
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
