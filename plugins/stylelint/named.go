package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Stylelint holds one setting for each of these rules: an object of properties and their values. Several rules of a
// book each own a part of it, under a key with a name, "<rule>:<name>", whose value is that part. Build merges the
// parts and names them, with their rule ids, in the setting's one message, which a config read and a finding both
// carry: "[id/name: property, property; id/name: property]".
var sharedRules = map[string]string{
	"declaration-property-value-allowed-list":    `Not allowed "%s: %s"`,
	"declaration-property-value-disallowed-list": `Disallowed "%s: %s"`,
}

const (
	// directives is the entry of the top-level setting that reports a disable comment with no description.
	directives = "reportDescriptionlessDisables"
	// directivesRule is the rule name the report gives such a comment.
	directivesRule = "--report-descriptionless-disables"
)

var (
	partName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	ruleID   = regexp.MustCompile(`^[a-z0-9]+([._-][a-z0-9]+)*$`)
	// reported is a finding of a shared setting with its mark: the property, then the mark's inside.
	reported = regexp.MustCompile(`(?s)^(?:Disallowed|Not allowed) "([^:"]+): .*" \[(.*)\] \([a-z-]+\)$`)
)

// part is one named entry of a shared setting.
type part struct {
	at         int
	key, name  string
	entry      wire.PresetEntry
	properties map[string]any
}

func splitPart(key string) (rule, name string, ok bool) {
	rule, name, ok = strings.Cut(key, ":")
	return rule, name, ok && sharedRules[rule] != ""
}

// readPart reads the i-th entry as a part of a shared setting.
func readPart(i int, e wire.PresetEntry) (part, error) {
	rule, name, _ := splitPart(e.Key)
	p := part{at: i, key: e.Key, name: name, entry: e}
	refuse := func(member, format string, args ...any) error {
		return plugin.Refusedf(fmt.Sprintf("/entries/%d/%s", i, member), "%s: "+format, append([]any{e.Key}, args...)...)
	}
	switch {
	case !partName.MatchString(name):
		return p, refuse("key", "a name is lower case letters and digits, with hyphens between them")
	case len(e.Rules) == 0 || slices.ContainsFunc(e.Rules, func(r string) bool { return !ruleID.MatchString(r) }):
		return p, refuse("rules", "the setting's message names the entry's rule, and the entry names none that can stand there")
	case len(e.Options) > 0 && string(e.Options) != "null":
		return p, refuse("options", "a named entry of %s holds its properties in value and takes no options: the setting is one, and its message is build's", rule)
	}
	if json.Unmarshal(e.Value, &p.properties) != nil || len(p.properties) == 0 {
		return p, refuse("value", "a named entry's value is an object of properties and their values")
	}
	for property, values := range p.properties {
		if property == "" || strings.Contains(property, "%") || strings.Contains(property, ", ") || strings.Contains(property, "; ") {
			return p, refuse("value", "the property %q cannot be named in the setting's message", property)
		}
		list, isList := values.([]any)
		if !isList {
			list = []any{values}
		}
		if len(list) == 0 || slices.ContainsFunc(list, func(v any) bool { s, ok := v.(string); return !ok || s == "" }) {
			return p, refuse("value", "the values of %q are a string or a list of strings", property)
		}
	}
	return p, nil
}

// writeShared is the one setting of each shared rule with parts, nil where every part is off, and what is not done: a
// part on trial beside one that is not is left out, since a setting has one severity.
func writeShared(byRule map[string][]part) (map[string]any, []wire.NotDone, error) {
	out := map[string]any{}
	var missed []wire.NotDone
	for _, rule := range slices.Sorted(maps.Keys(byRule)) {
		parts := byRule[rule]
		slices.SortFunc(parts, func(a, b part) int { return strings.Compare(a.name, b.name) })
		var on, trial []part
		for _, p := range parts {
			switch {
			case p.entry.Off:
			case p.entry.Trial:
				trial = append(trial, p)
			default:
				on = append(on, p)
			}
		}
		severity := wire.SeverityError
		switch {
		case len(on) > 0:
			for _, p := range trial {
				for _, id := range p.entry.Rules {
					missed = append(missed, wire.NotDone{Rule: id, What: whatEntry, Folders: []string{}, Why: p.key + " is on trial and is not written: " + rule + " has one severity, and its other parts are enforced"})
				}
			}
			if on[0].entry.Severity == wire.SeverityWarning {
				severity = wire.SeverityWarning
			}
		case len(trial) > 0:
			on, severity = trial, wire.SeverityWarning
		default:
			out[rule] = nil
			continue
		}
		merged := map[string]any{}
		owner := map[string]part{}
		var marks []string
		for _, p := range on {
			at := fmt.Sprintf("/entries/%d", p.at)
			if !p.entry.Trial {
				switch p.entry.Severity {
				case "", wire.SeverityError, wire.SeverityWarning:
				default:
					return nil, nil, plugin.Refusedf(at+"/severity", "Stylelint has no severity %q", p.entry.Severity)
				}
				if (p.entry.Severity == wire.SeverityWarning) != (severity == wire.SeverityWarning) {
					return nil, nil, plugin.Refusedf(at+"/severity", "%s and %s state two severities, and %s has one", on[0].key, p.key, rule)
				}
			}
			for _, property := range slices.Sorted(maps.Keys(p.properties)) {
				if first, ok := owner[property]; ok && !reflect.DeepEqual(merged[property], p.properties[property]) {
					return nil, nil, plugin.Refusedf(at+"/value", "%s and %s state %q with two values, and %s holds one for a property", first.key, p.key, property, rule)
				}
				owner[property], merged[property] = p, p.properties[property]
			}
			marks = append(marks, strings.Join(p.entry.Rules, ", ")+"/"+p.name+": "+strings.Join(slices.Sorted(maps.Keys(p.properties)), ", "))
		}
		out[rule] = []any{merged, map[string]any{"message": sharedRules[rule] + " [" + strings.Join(marks, "; ") + "]", "severity": severity}}
	}
	return out, missed, nil
}

// owners is the properties each name of a mark's inside lists, false where it is not one this plugin writes.
func owners(inside string) (map[string][]string, bool) {
	out := map[string][]string{}
	for _, one := range strings.Split(inside, "; ") {
		_, rest, ok := strings.Cut(one, "/")
		if !ok {
			return nil, false
		}
		name, properties, ok := strings.Cut(rest, ": ")
		if !ok || !partName.MatchString(name) || properties == "" {
			return nil, false
		}
		out[name] = strings.Split(properties, ", ")
	}
	return out, true
}

// split reads a shared setting whose message holds the mark as one entry for each name, with the properties of its
// name that the setting still holds; a property no name lists stays under the rule's own key. Any other entry is
// answered as it is.
func split(e wire.Entry) ([]wire.Entry, error) {
	prefix := sharedRules[e.Key]
	if prefix == "" || !e.On || len(e.Options) == 0 {
		return []wire.Entry{e}, nil
	}
	var options map[string]json.RawMessage
	var message string
	if json.Unmarshal(e.Options, &options) != nil || json.Unmarshal(options["message"], &message) != nil {
		return []wire.Entry{e}, nil
	}
	inside, ok := strings.CutPrefix(message, prefix+" [")
	inside, closed := strings.CutSuffix(inside, "]")
	if !ok || !closed {
		return []wire.Entry{e}, nil
	}
	names, ok := owners(inside)
	var held map[string]json.RawMessage
	if !ok || json.Unmarshal(e.Value, &held) != nil {
		return []wire.Entry{e}, nil
	}
	delete(options, "message")
	with := func(key string, properties map[string]json.RawMessage) (wire.Entry, error) {
		out := wire.Entry{Key: key, On: true, Severity: e.Severity}
		value, err := json.Marshal(properties)
		if err != nil {
			return out, plugin.Bugf("the value of %s did not encode: %v", key, err)
		}
		out.Value = value
		if len(options) > 0 {
			if out.Options, err = json.Marshal(options); err != nil {
				return out, plugin.Bugf("the options of %s did not encode: %v", key, err)
			}
		}
		return out, nil
	}
	var out []wire.Entry
	rest := maps.Clone(held)
	for _, name := range slices.Sorted(maps.Keys(names)) {
		part := map[string]json.RawMessage{}
		for _, property := range names[name] {
			if v, ok := held[property]; ok {
				part[property] = v
				delete(rest, property)
			}
		}
		if len(part) == 0 {
			continue
		}
		entry, err := with(e.Key+":"+name, part)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	if len(rest) > 0 {
		entry, err := with(e.Key, rest)
		if err != nil {
			return nil, err
		}
		out = append(out, entry)
	}
	return out, nil
}

// keys is the entries a finding belongs to: the descriptionless directive's entry, each name of a shared setting's
// mark that lists the reported property, and otherwise the reported rule.
func keys(rule, text string) []string {
	if rule == directivesRule {
		return []string{directives}
	}
	m := reported.FindStringSubmatch(text)
	if sharedRules[rule] == "" || m == nil {
		return []string{rule}
	}
	names, ok := owners(m[2])
	if !ok {
		return []string{rule}
	}
	var out []string
	for _, name := range slices.Sorted(maps.Keys(names)) {
		if slices.ContainsFunc(names[name], func(p string) bool { return covers(p, m[1]) }) {
			out = append(out, rule+":"+name)
		}
	}
	if len(out) == 0 {
		return []string{rule}
	}
	return out
}

// covers is whether a property key of the setting is about the reported property: the same name, or a /regex/ that
// matches it. A regex Go cannot compile covers nothing, and its findings stay under the rule.
func covers(key, property string) bool {
	body, ok := strings.CutPrefix(key, "/")
	if !ok {
		return key == property
	}
	flags := ""
	if end := strings.LastIndex(body, "/"); end >= 0 {
		body, flags = body[:end], body[end+1:]
	}
	if strings.Contains(flags, "i") {
		body = "(?i)" + body
	}
	re, err := regexp.Compile(body)
	return err == nil && re.MatchString(property)
}

// directiveEntry is the printed top-level setting: true or false, alone or first of a list with a severity.
func directiveEntry(raw json.RawMessage, def string) (wire.Entry, error) {
	e := wire.Entry{Key: directives}
	var setting []json.RawMessage
	if json.Unmarshal(raw, &setting) != nil {
		setting = []json.RawMessage{raw}
	}
	var on bool
	if len(setting) == 0 || (string(setting[0]) != "null" && json.Unmarshal(setting[0], &on) != nil) {
		return e, plugin.Unreadablef("/have", "%s is neither true nor false", directives)
	}
	if !on {
		return e, nil
	}
	severity := def
	if len(setting) == 2 {
		var secondary struct {
			Severity *string `json:"severity"`
			Except   []any   `json:"except"`
		}
		if json.Unmarshal(setting[1], &secondary) != nil || len(secondary.Except) > 0 {
			return e, plugin.Unreadablef("/have", "%s excepts rules, which no entry states", directives)
		}
		if secondary.Severity != nil {
			severity = *secondary.Severity
		}
	}
	e.On = true
	switch severity {
	case "", "error":
		e.Severity = wire.SeverityError
	case "warning":
		e.Severity = wire.SeverityWarning
	default:
		return e, plugin.Unreadablef("/have", "the severity %q of %s is neither error nor warning", severity, directives)
	}
	return e, nil
}

// writeDirectives is the top-level setting of the entry.
func writeDirectives(i int, e wire.PresetEntry) (any, error) {
	at := fmt.Sprintf("/entries/%d", i)
	if (len(e.Value) > 0 && string(e.Value) != "null") || (len(e.Options) > 0 && string(e.Options) != "null") {
		return nil, plugin.Refusedf(at+"/value", "%s takes no value and no options: it is on or off", directives)
	}
	if e.Off {
		return false, nil
	}
	severity := e.Severity
	switch severity {
	case "":
		severity = wire.SeverityError
	case wire.SeverityError, wire.SeverityWarning:
	default:
		return nil, plugin.Refusedf(at+"/severity", "Stylelint has no severity %q", severity)
	}
	return []any{true, map[string]any{"severity": severity}}, nil
}
