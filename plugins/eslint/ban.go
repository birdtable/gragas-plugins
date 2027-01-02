package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A ban is one restricted import or one restricted syntax of a book, bound under a key of its own,
// "<rule>:<name>". ESLint holds one setting per rule, so the preset merges the bans of a rule into it in the order of
// their keys, and opens each one's message with the ids of the rules that bind it and its name: "[id/name] ". The
// read of a config and the findings of a run find a ban again by that mark.

// banRules are the rules a book may bind one ban at a time. The imports rule of typescript-eslint is none of them:
// it gathers allowTypeImports over all paths of a name and over all patterns, so one member lifts another for type
// imports. ESLint's own rule keeps it per member.
var banRules = []string{"no-restricted-imports", "no-restricted-syntax"}

const syntaxRule = "no-restricted-syntax"

// trialPrefix is the second name of a core rule that holds its bans on trial beside enforced ones: a rule has one
// level, and a ban on trial is reported without blocking. builtinImport brings in the rules that second name runs.
const (
	trialPrefix   = "trial-bans"
	builtinImport = "import { builtinRules } from \"eslint/use-at-your-own-risk\";\n"
)

// trialMember is how a config object registers the second name, and trialPlugin the one plugin every such object takes.
const (
	trialName   = "trialBans"
	trialMember = `"` + trialPrefix + `": ` + trialName
)

func trialPlugin() string {
	var rules []string
	for _, rule := range banRules {
		name := quote(rule)
		rules = append(rules, name+": builtinRules.get("+name+")")
	}
	return "const " + trialName + " = { rules: { " + strings.Join(rules, ", ") + " } };\n"
}

// coreRule is a rule's id without the prefix of the bans on trial.
func coreRule(id string) string {
	if rule, ok := strings.CutPrefix(id, trialPrefix+"/"); ok && slices.Contains(banRules, rule) {
		return rule
	}
	return id
}

var (
	banName = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
	ruleID  = regexp.MustCompile(`^[A-Za-z0-9._-]+$`)
	// banMark is the mark at the start of a ban's message, with the space after it.
	banMark = regexp.MustCompile(`^\[[A-Za-z0-9._-]+(?:, [A-Za-z0-9._-]+)*/([a-z0-9]+(?:-[a-z0-9]+)*)\](?: |$)`)
	// foundMark is the mark in a finding's message: at its start, or after the words ESLint ends its own sentence in
	// before a ban's message. The import path ESLint names before them can hold brackets of its own.
	foundMark = regexp.MustCompile(`(?:^|(?:restricted|being used|by a pattern|allowed|allowed from '[^']*')\. )\[[A-Za-z0-9._-]+(?:, [A-Za-z0-9._-]+)*/([a-z0-9]+(?:-[a-z0-9]+)*)\](?: |$)`)
)

// splitBan is the rule and the name of a key that binds a ban.
func splitBan(key string) (rule, name string, ok bool) {
	rule, name, ok = strings.Cut(key, ":")
	return rule, name, ok
}

// marshal is JSON with <, > and & as themselves: a selector is read by a person.
func marshal(v any) (json.RawMessage, error) {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		return nil, plugin.Bugf("a value has no JSON form: %v", err)
	}
	return bytes.TrimRight(b.Bytes(), "\n"), nil
}

// object is one member of a ban: a path, a pattern or a selector.
type object = map[string]any

// ban is a binding of one key "<rule>:<name>", as read from its options.
type ban struct {
	at              int
	key, rule, name string
	entry           wire.PresetEntry
	paths, patterns []object // of an imports rule
	selector        object   // of no-restricted-syntax
}

// text is a member of o that is a string, "" where it is none.
func text(o object, key string) string {
	s, _ := o[key].(string)
	return s
}

// readBan reads the i-th entry as a ban. Its content stands in options, each member an object, so that the read of a
// config gives back exactly what the book states.
func readBan(i int, e wire.PresetEntry) (ban, error) {
	rule, name, _ := splitBan(e.Key)
	b := ban{at: i, key: e.Key, rule: rule, name: name, entry: e}
	refuse := func(member, format string, args ...any) error {
		return plugin.Refusedf(fmt.Sprintf("/entries/%d/%s", i, member), "%s: "+format, append([]any{e.Key}, args...)...)
	}
	switch {
	case !slices.Contains(banRules, rule):
		return b, refuse("key", "the rules bound one ban at a time are %v", banRules)
	case !banName.MatchString(name):
		return b, refuse("key", "a ban's name is lower case letters and digits, with hyphens between them")
	case len(e.Rules) == 0 || slices.ContainsFunc(e.Rules, func(r string) bool { return !ruleID.MatchString(r) }):
		return b, refuse("rules", "a ban's message opens with the id of its rule, and the entry names none that can stand there")
	case stated(e.Value) != "":
		return b, refuse("value", "a ban is stated in options, not in value")
	}
	var o object
	if s := stated(e.Options); s == "" || json.Unmarshal([]byte(s), &o) != nil || len(o) == 0 {
		return b, refuse("options", "a ban is stated in options, as an object")
	}
	if rule == syntaxRule {
		for k := range o {
			if k != "selector" && k != "message" {
				return b, refuse("options", "a syntax ban holds selector and message, not %q", k)
			}
		}
		if _, set := o["message"]; set && text(o, "message") == "" {
			return b, refuse("options", "its message is not a string, or is empty")
		}
		if text(o, "selector") == "" {
			return b, refuse("options", "a syntax ban holds a selector")
		}
		if text(o, "message") == syntaxDefault(text(o, "selector")) {
			return b, refuse("options", "its message is the one ESLint writes for this selector, which reads back as none: leave message out")
		}
		b.selector = o
		return b, nil
	}
	for _, k := range slices.Sorted(maps.Keys(o)) {
		list, _ := o[k].([]any)
		if (k != "paths" && k != "patterns") || len(list) == 0 {
			return b, refuse("options", "an import ban holds paths and patterns, each a list that is not empty")
		}
		for _, m := range list {
			item, ok := m.(object)
			_, set := item["message"]
			switch {
			case !ok:
				return b, refuse("options", "each of %s is an object", k)
			case k == "paths" && text(item, "name") == "":
				return b, refuse("options", "each of paths names a module in name")
			case k == "patterns" && item["group"] == nil && text(item, "regex") == "":
				return b, refuse("options", "each of patterns holds a group or a regex")
			case set && text(item, "message") == "":
				return b, refuse("options", "a message is not a string, or is empty")
			}
			if k == "paths" {
				b.paths = append(b.paths, item)
			} else {
				b.patterns = append(b.patterns, item)
			}
		}
	}
	return b, nil
}

// readBans is the bans of the entries, by rule, in the order of their keys. A rule bound both by its plain key and by
// bans is refused, since ESLint holds one setting for it.
func readBans(entries []wire.PresetEntry) (map[string][]ban, error) {
	out := map[string][]ban{}
	for i, e := range entries {
		// the second name is the preset's own to write: an entry keyed under it would be written over
		if strings.HasPrefix(e.Key, trialPrefix+"/") {
			return nil, plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%s: a key under %s is written by the preset alone", e.Key, trialPrefix)
		}
		if _, _, ok := splitBan(e.Key); !ok {
			continue
		}
		b, err := readBan(i, e)
		if err != nil {
			return nil, err
		}
		out[b.rule] = append(out[b.rule], b)
	}
	for i, e := range entries {
		if bans := out[e.Key]; len(bans) > 0 {
			return nil, plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%s is bound by its plain key and by %s: ESLint holds one setting for the rule, so bind each ban under a name", e.Key, bans[0].key)
		}
	}
	for rule, bans := range out {
		slices.SortStableFunc(bans, func(a, b ban) int { return strings.Compare(a.name, b.name) })
		out[rule] = joined(bans)
	}
	return out, nil
}

// joined is one ban where two rules bind it alike, as they do with files of their own, under the ids of both. One
// stated otherwise stays twice, and the writer refuses the two.
func joined(bans []ban) []ban {
	var out []ban
	for _, b := range bans {
		at := slices.IndexFunc(out, func(o ban) bool {
			return o.key == b.key && o.entry.Severity == b.entry.Severity && o.entry.Trial == b.entry.Trial && o.entry.Off == b.entry.Off &&
				string(o.entry.Value) == string(b.entry.Value) && string(o.entry.Options) == string(b.entry.Options)
		})
		if at < 0 {
			out = append(out, b)
			continue
		}
		rules := slices.Concat(out[at].entry.Rules, b.entry.Rules)
		slices.Sort(rules)
		out[at].entry.Rules = slices.Compact(rules)
	}
	return out
}

// names is the string members of a list.
func names(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, m := range list {
		if s, ok := m.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// contradiction refuses two bans of a rule the one setting cannot hold both of: levels that differ, one selector
// twice, and an import that one ban allows by name and another forbids.
func contradiction(bans []ban) error {
	for i, b := range bans {
		for _, a := range bans[:i] {
			why := ""
			switch {
			case a.entry.Severity != b.entry.Severity:
				why = "their severities differ, and ESLint holds one for the rule"
			case b.rule == syntaxRule && text(a.selector, "selector") == text(b.selector, "selector"):
				why = "both state the selector " + text(a.selector, "selector") + ", and ESLint keeps one message for it"
			}
			for _, p := range a.paths {
				for _, q := range b.paths {
					for _, pair := range [][2]object{{p, q}, {q, p}} {
						allowed := names(pair[0]["allowImportNames"])
						if text(p, "name") == text(q, "name") && slices.ContainsFunc(names(pair[1]["importNames"]), func(n string) bool { return slices.Contains(allowed, n) }) {
							why = "one allows by name an import of " + text(p, "name") + " that the other forbids"
						}
					}
				}
			}
			if why != "" {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d", b.at), "%s and %s contradict: %s", a.key, b.key, why)
			}
		}
	}
	return nil
}

// marked is a copy of a ban's member whose message opens with the ban's mark, followed by the book's message, or by
// otherwise where it states none.
func (b ban) marked(o object, otherwise string) object {
	out := maps.Clone(o)
	message := text(o, "message")
	if message == "" {
		message = otherwise
	}
	mark := "[" + strings.Join(b.entry.Rules, ", ") + "/" + b.name + "]"
	if message != "" {
		mark += " " + message
	}
	out["message"] = mark
	return out
}

// syntaxDefault is ESLint's own message for a selector with none.
func syntaxDefault(selector string) string { return "Using '" + selector + "' is not allowed." }

// writeBans is the one setting of each rule with bans, and the notes of the bans left out, those switched off. Bans
// on trial beside enforced ones are the setting of the rule under its second name, at warn.
func writeBans(byRule map[string][]ban) (map[string]json.RawMessage, []string, error) {
	out := map[string]json.RawMessage{}
	var notes []string
	for _, rule := range slices.Sorted(maps.Keys(byRule)) {
		var on, trial []ban
		for _, b := range byRule[rule] {
			switch {
			case b.entry.Off:
				notes = append(notes, b.key+" is off and is not in "+rule)
			case b.entry.Trial:
				trial = append(trial, b)
			default:
				on = append(on, b)
			}
		}
		// a trial ban's severity is not its level: it is written as warn
		for i := range trial {
			trial[i].entry.Severity = wire.SeverityWarning
		}
		level := "error"
		switch {
		case len(on) > 0:
			if len(trial) > 0 {
				v, err := writeRule(rule, "warn", trial)
				if err != nil {
					return nil, nil, err
				}
				out[trialPrefix+"/"+rule] = v
			}
			if on[0].entry.Severity == wire.SeverityWarning {
				level = "warn"
			}
		case len(trial) > 0:
			on, level = trial, "warn"
		default:
			v, err := marshal("off")
			if err != nil {
				return nil, nil, err
			}
			out[rule] = v
			continue
		}
		v, err := writeRule(rule, level, on)
		if err != nil {
			return nil, nil, err
		}
		out[rule] = v
	}
	return out, notes, nil
}

// writeRule is the setting of one rule that holds these bans at this level.
func writeRule(rule, level string, on []ban) (json.RawMessage, error) {
	if err := contradiction(on); err != nil {
		return nil, err
	}
	written := []any{level}
	if rule == syntaxRule {
		for _, b := range on {
			written = append(written, b.marked(b.selector, syntaxDefault(text(b.selector, "selector"))))
		}
	} else {
		options := object{}
		var paths, patterns []object
		for _, b := range on {
			for _, p := range b.paths {
				paths = append(paths, b.marked(p, ""))
			}
			for _, p := range b.patterns {
				patterns = append(patterns, b.marked(p, ""))
			}
		}
		if len(paths) > 0 {
			options["paths"] = paths
		}
		if len(patterns) > 0 {
			options["patterns"] = patterns
		}
		written = append(written, options)
	}
	v, err := marshal(written)
	if err != nil {
		return nil, err
	}
	return v, nil
}

// unmarked is the ban's name a member's message is marked with and the member without the mark, or "" and the member
// as it is.
func unmarked(o object, selector string) (string, object) {
	m := banMark.FindStringSubmatch(text(o, "message"))
	if m == nil {
		return "", o
	}
	out := maps.Clone(o)
	rest := strings.TrimPrefix(text(o, "message"), m[0])
	if rest == "" || (selector != "" && rest == syntaxDefault(selector)) {
		delete(out, "message")
	} else {
		out["message"] = rest
	}
	return m[1], out
}

// split sorts the arguments a printed config gives a rule of banRules by the ban each member is marked with, "" for a
// member with no mark: the value each key states. It answers false where no member is marked, and the rule reads as
// any other.
func split(rule string, args []json.RawMessage) (map[string]any, bool, error) {
	var list []any
	for _, a := range args {
		var v any
		if err := json.Unmarshal(a, &v); err != nil {
			return nil, false, plugin.Unreadablef("/have", "the printed config's %s does not read: %v", rule, err)
		}
		list = append(list, v)
	}
	out := map[string]any{}
	found := false
	if rule == syntaxRule {
		byName := map[string][]any{}
		for _, m := range list {
			name := ""
			if o, ok := m.(object); ok {
				name, m = unmarked(o, text(o, "selector"))
			}
			found = found || name != ""
			byName[name] = append(byName[name], m)
		}
		// one member is the ban, or the plain key's first option as any rule's is read; a ban with several is not the
		// book's, and stands as the list
		for name, ms := range byName {
			if name == "" || len(ms) == 1 {
				out[name] = ms[0]
			} else {
				out[name] = ms
			}
		}
		return out, found, nil
	}
	byName := map[string]object{}
	add := func(kind string, m any) {
		name := ""
		if o, ok := m.(object); ok {
			name, m = unmarked(o, "")
		}
		found = found || name != ""
		if byName[name] == nil {
			byName[name] = object{}
		}
		l, _ := byName[name][kind].([]any)
		byName[name][kind] = append(l, m)
	}
	for _, m := range list {
		o, ok := m.(object)
		if ok && (o["paths"] != nil || o["patterns"] != nil) {
			for _, kind := range []string{"paths", "patterns"} {
				l, _ := o[kind].([]any)
				for _, item := range l {
					add(kind, item)
				}
			}
			continue
		}
		add("paths", m)
	}
	for name, o := range byName {
		out[name] = o
	}
	return out, found, nil
}

// readArgs gives each entry of a rule that takes a list, or that holds bans, what the printed config's arguments
// state: the declarative read takes the first argument alone. A rule whose members are marked is read as one entry
// per ban, with the unmarked members left under the plain key.
func readArgs(resp wire.EntriesResponse, have []wire.Result) (wire.EntriesResponse, error) {
	rules, err := printedRules(have)
	if err != nil || rules == nil {
		return resp, err
	}
	var out []wire.Entry
	// the keys the core rules give: where a ban stands under both names, the core rule's entry is the one given
	core := map[string]bool{}
	var second []wire.Entry
	for _, e := range resp.Entries {
		var args []json.RawMessage
		if r := rules[e.Key]; len(r) > 1 {
			args = r[1:]
		}
		if rule := coreRule(e.Key); slices.Contains(banRules, rule) {
			parts, found, err := split(rule, args)
			if err != nil {
				return resp, err
			}
			if found {
				for name, v := range parts {
					part := e
					part.Key = rule
					if name != "" {
						part.Key = rule + ":" + name
					}
					options, err := marshal(v)
					if err != nil {
						return resp, err
					}
					part.Value, part.Options = nil, wire.Value(options)
					// a project may register anything under the second name, so what stands there never counts above a warning
					if rule != e.Key {
						if part.On {
							part.Severity = wire.SeverityWarning
						}
						second = append(second, part)
						continue
					}
					core[part.Key] = true
					out = append(out, part)
				}
				continue
			}
		}
		e, err = asList(e, args)
		if err != nil {
			return resp, err
		}
		core[e.Key] = true
		out = append(out, e)
	}
	for _, e := range second {
		if !core[e.Key] {
			out = append(out, e)
		}
	}
	if out != nil {
		slices.SortFunc(out, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
		resp.Entries = out
	}
	return resp, nil
}

// printedRules is the rules of the last print in have, nil where it has none.
func printedRules(have []wire.Result) (map[string][]json.RawMessage, error) {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind != wire.KindRun || have[i].Stdout == nil {
			continue
		}
		var rules map[string]json.RawMessage
		p, err := decoded(have[i].Stdout.Data)
		if err == nil {
			err = member(p.Rules, &rules)
		}
		if err != nil {
			return nil, plugin.Unreadablef(fmt.Sprintf("/have/%d/stdout", i), "the printed config's rules do not read: %v", err)
		}
		out := map[string][]json.RawMessage{}
		for k, v := range rules {
			var r []json.RawMessage
			if json.Unmarshal(v, &r) == nil {
				out[k] = r
			}
		}
		return out, nil
	}
	return nil, nil
}

// sameRule drops, of the two prints' merged entries, each ban that only one of them holds, or that they state
// otherwise, where both set the rule: ESLint replaces a setting where a later config object sets it again, so a ban
// held for one of the two files alone is not held.
func sameRule(byKey map[string]wire.Entry, js, ts []wire.Entry) {
	index := func(es []wire.Entry) (map[string]wire.Entry, map[string]bool) {
		keys, rules := map[string]wire.Entry{}, map[string]bool{}
		for _, e := range es {
			keys[e.Key] = e
			rule, _, _ := splitBan(e.Key)
			rules[rule] = true
		}
		return keys, rules
	}
	jsKeys, jsRules := index(js)
	tsKeys, tsRules := index(ts)
	for key := range byKey {
		rule, _, ok := splitBan(key)
		if !ok || !jsRules[rule] || !tsRules[rule] {
			continue
		}
		a, inJS := jsKeys[key]
		b, inTS := tsKeys[key]
		if !inJS || !inTS || !bytes.Equal(a.Options, b.Options) {
			delete(byKey, key)
		}
	}
}
