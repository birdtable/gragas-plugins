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
	// extendPath is [extend] path as written; base is the file the path names, when its rules were merged in.
	extendPath string
	base       string
	// unlisted is a config that extends the built file, which was not given with it.
	unlisted bool
}

// rule is one [[rules]] table of the config: its id, and whether it is reported at all (skipReport, for a rule another
// one requires).
type rule struct {
	id   string
	skip bool
}

// cwdLine is the working folder the plugin states for the run, and what a relative [extend] path resolves against.
const cwdLine = "gitleaks runs with the scratch folder as its working folder, the one that holds the placed preset and the project's config: a relative [extend] path resolves against it, and a path that is absolute or leaves it is refused"

// The keys the plugin serves in each table, in lower case. Any other key is refused.
var (
	topKeys      = []string{"title", "description", "minversion", "extend", "rules"}
	extendKeys   = []string{"path", "url", "usedefault", "disabledrules"}
	ruleKeys     = []string{"id", "description", "path", "regex", "secretgroup", "entropy", "keywords", "tags", "required", "skipreport"}
	requiredKeys = []string{"id", "withinlines", "withincolumns"}
)

// readConfig finds the TOML config of the request and reads it. No config is gitleaks's default, which the plan then
// places. A path the plan could not place, a file that is not TOML, an ignore file, and a config that reaches beyond
// its files are refused. A second TOML file is read only as the file the first one names by [extend] path, and it is held
// to the same keys. The default rules must be in: useDefault = true, in the config or in the file it extends.
func readConfig(config []wire.Config) (settings, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	var at []int
	for i, c := range config {
		base := path.Base(c.Path)
		switch {
		case strings.EqualFold(base, ignoreName):
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s is an ignore file, which lifts findings by fingerprint: the plugin serves none, so a run reports what the project's own scan would not", c.Path)
		case !strings.EqualFold(path.Ext(base), ".toml"):
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "gitleaks reads one TOML config, and %s is not one", c.Path)
		case len(at) >= 2:
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "gitleaks reads one config, and %s is a third beside %s and %s", c.Path, config[at[0]].Path, config[at[1]].Path)
		}
		at = append(at, i)
	}
	if len(at) == 0 {
		return settings{name: defaultName, text: defaultText, useDefault: true, disabled: map[string]bool{}}, nil
	}
	read := make([]settings, len(at))
	for k, i := range at {
		c := config[i]
		if c.Data == nil {
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "%s came with no bytes (a file over 1 MiB): the plugin reads a config the engine gives it, and a gitleaks config is not that long", c.Path)
		}
		s, err := parse(c.Data.Text(), fmt.Sprintf("/config/%d/data", i))
		if err != nil {
			return s, err
		}
		s.name = c.Path
		read[k] = s
	}
	main := 0
	if len(at) == 2 {
		main = -1
		for k := range read {
			if read[k].extendPath == "" {
				continue
			}
			if p, err := resolveExtend(read[k].extendPath, fmt.Sprintf("/config/%d/data", at[k])); err != nil {
				return settings{}, err
			} else if p == path.Clean(read[1-k].name) {
				main = k
			}
		}
		if main < 0 {
			return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", at[1]), "gitleaks reads one config, and %s is a second beside %s that the first does not name by [extend] path", config[at[1]].Path, config[at[0]].Path)
		}
	}
	s := read[main]
	if s.extendPath == "" {
		if !s.useDefault {
			return settings{}, noDefaults(at[main])
		}
		return s, nil
	}
	where := fmt.Sprintf("/config/%d/data", at[main])
	p, err := resolveExtend(s.extendPath, where)
	if err != nil {
		return settings{}, err
	}
	if len(at) == 1 && p == builtPath {
		// The built file reads the default rules, and it is read before the run.
		s.base, s.unlisted = builtPath, true
		return s, nil
	}
	if len(at) == 1 {
		return settings{}, plugin.Refusedf(where, "[extend] path '%s' resolves to %s in the working folder, and the project's config set does not hold that file, so the rules there would not be read", s.extendPath, p)
	}
	base := read[1-main]
	if base.extendPath != "" {
		return settings{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", at[1-main]), "%s is extended by %s and itself extends another file: the plugin reads one level", base.name, s.name)
	}
	if !base.useDefault {
		return settings{}, noDefaults(at[1-main])
	}
	merged := make([]rule, 0, len(base.rules)+len(s.rules))
	for _, r := range base.rules {
		if !s.disabled[r.id] {
			merged = append(merged, r)
		}
	}
	s.rules = append(merged, s.rules...)
	// The base is loaded as a config of its own, so its useDefault brings the default rules in and its disabledRules
	// takes them out: both carry into the listing beside the main file's.
	s.useDefault = true
	disabled := map[string]bool{}
	for id := range base.disabled {
		disabled[id] = true
	}
	for id := range s.disabled {
		disabled[id] = true
	}
	s.disabled = disabled
	s.base = base.name
	return s, nil
}

// noDefaults refuses a config that leaves gitleaks's default rules out.
func noDefaults(i int) error {
	return plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "the default rules are left out: set useDefault = true under [extend], and switch a single rule off with disabledRules")
}

// resolveExtend is the file an [extend] path names, in the folder the run works in: a relative path is cleaned and
// resolved against the working folder (cwdLine). A path that is absolute, or that leaves the folder, is refused, naming
// the path and the rule. A link out of the folder cannot be seen in text; the engine places plain files only.
func resolveExtend(raw, at string) (string, error) {
	p := strings.ReplaceAll(raw, `\`, "/")
	if strings.HasPrefix(p, "/") || (len(p) >= 2 && p[1] == ':') {
		return "", plugin.Refusedf(at, "[extend] path '%s' is absolute, and a path must stay inside the working folder (%s)", raw, cwdLine)
	}
	c := path.Clean(p)
	if c == ".." || strings.HasPrefix(c, "../") {
		return "", plugin.Refusedf(at, "[extend] path '%s' leaves the working folder, and a path must stay inside it (%s)", raw, cwdLine)
	}
	return c, nil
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
	if err := served(top, topKeys, at, "the config"); err != nil {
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

// readExtend reads [extend]. A url names rules in another file, which the plugin never reads: they would be entries it
// cannot list (and gitleaks 8.30 reads no url at all, so those rules are not in a scan either). A path is kept, for
// readConfig to resolve under the working folder.
func (s *settings) readExtend(v any, at string) error {
	table, ok := v.(map[string]any)
	if !ok {
		return plugin.Refusedf(at, "extend is %s, and it is a table ([extend])", kind(v))
	}
	ext, err := folded(table, at, "[extend]")
	if err != nil {
		return err
	}
	if err := served(ext, extendKeys, at, "[extend]"); err != nil {
		return err
	}
	if v, set := ext["url"]; set && v != "" {
		return plugin.Refusedf(at, "[extend] names a url (%v): the rules of another file are not read by the plugin, so they would not be entries", v)
	}
	if v, set := ext["path"]; set && v != "" {
		p, ok := v.(string)
		if !ok {
			return plugin.Refusedf(at, "[extend] path is %s, and it is text", kind(v))
		}
		s.extendPath = p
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
	if err := served(fields, ruleKeys, at, fmt.Sprintf("rule %d", i+1)); err != nil {
		return rule{}, err
	}
	if err := readRequired(fields["required"], at, i); err != nil {
		return rule{}, err
	}
	id, ok := fields["id"].(string)
	if !ok || id == "" {
		return rule{}, plugin.Refusedf(at, "rule %d has no id, and gitleaks refuses a rule without one", i+1)
	}
	if slices.Contains(defaultRules(), id) {
		return rule{}, plugin.Refusedf(at, "rule %s has the id of a default rule, which gitleaks would merge it into and change what that rule reports: give it an id of its own", id)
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

// readRequired holds the tables of a rule's required list to the keys the plugin serves.
func readRequired(v any, at string, i int) error {
	if v == nil {
		return nil
	}
	list, ok := v.([]any)
	if !ok {
		return plugin.Refusedf(at, "rule %d: required is %s, and it is a list of tables", i+1, kind(v))
	}
	for _, e := range list {
		table, ok := e.(map[string]any)
		if !ok {
			return plugin.Refusedf(at, "rule %d: required holds %s, and it holds tables", i+1, kind(e))
		}
		what := fmt.Sprintf("required of rule %d", i+1)
		fields, err := folded(table, at, what)
		if err != nil {
			return err
		}
		if err := served(fields, requiredKeys, at, what); err != nil {
			return err
		}
	}
	return nil
}

// served refuses the first key of a table that is not among keys.
func served(table map[string]any, keys []string, at, what string) error {
	for _, key := range slices.Sorted(maps.Keys(table)) {
		if !slices.Contains(keys, key) {
			return plugin.Refusedf(at, "%s sets %s, which the plugin does not serve: the keys it serves there are %s", what, key, strings.Join(keys, ", "))
		}
	}
	return nil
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
