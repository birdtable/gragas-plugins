package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// directivesKey is the one setting an entry may name: it is a member of a config object's linterOptions, not a rule.
const directivesKey = "linterOptions.reportUnusedDisableDirectives"

// noInlineKey is the entry a read holds where the config turns inline comments off. No preset writes it.
const noInlineKey = "linterOptions.noInlineConfig"

// noRule is the names of a config object's members and of their settings: none is a rule of ESLint, so a key that is
// one of them has no place in the preset.
var noRule = []string{
	"allowDefaultProject", "ecmaVersion", "files", "globals", "ignores", "language", "languageOptions", "linterOptions",
	"name", "noInlineConfig", "parser", "parserOptions", "plugins", "processor", "projectService",
	"reportUnusedDisableDirectives", "reportUnusedInlineConfigs", "rules", "settings", "sourceType",
}

// refuseNoPlace refuses, by name, an entry the preset has no place for: a key with a dot that is not the setting, the
// name of a config object's member, and options or a value on the setting, which takes a severity alone. A rule's value
// is its one option: it is a string or a number, and stands alone, not beside options.
// An entry that is on has to have a severity ESLint has a level for, or it is a trial's, which is written as warn:
// ESLint refuses the whole file for an entry written with none.
func refuseNoPlace(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if !e.Off && !e.Trial && e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning {
			at := fmt.Sprintf("/entries/%d/severity", i)
			if e.Severity == "" {
				return plugin.Refusedf(at, "%s has no severity, and ESLint takes no entry without one", e.Key)
			}
			return plugin.Refusedf(at, "%s has the severity %s, and ESLint has error and warn alone", e.Key, e.Severity)
		}
		if member, mark := heldMark(e); mark != "" {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/%s", i, member), "%s holds %s among its %s, which is a mark the build writes JavaScript in place of", e.Key, mark, member)
		}
		if _, _, ok := splitBan(e.Key); ok {
			continue // readBan says what a ban may hold
		}
		if err := refuseNoStylesheet(i, e); err != nil {
			return err
		}
		if err := refuseList(i, e); err != nil {
			return err
		}
		var options map[string]json.RawMessage
		said := json.Unmarshal(e.Options, &options) == nil
		if said && options[keptOptions] != nil {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s has %s among its options: the config read writes it, and it is no option of the rule", e.Key, keptOptions)
		}
		for _, member := range []string{tableReleaseKey, uncheckedRelease} {
			if said && options[member] != nil {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s has %s among its options: the config read writes it, and it is no option of the rule", e.Key, member)
			}
		}
		for _, member := range []string{notFor, onlyFor, notJudgedFor} {
			if said && options[member] != nil {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s has %s among its options: it says where the config read has the rule, and is no option of the rule", e.Key, member)
			}
		}
		_, _, list := listOf(e)
		if v := string(e.Value); !list && v != "" && v != "null" {
			at := fmt.Sprintf("/entries/%d/value", i)
			switch {
			case e.Key == directivesKey:
				return plugin.Refusedf(at, "%s takes a severity and no value", e.Key)
			case !isScalar(e.Value):
				return plugin.Refusedf(at, "the value %s of %s is not written by this plugin: a value is a string or a number", v, e.Key)
			case len(e.Options) > 0 && string(e.Options) != "null":
				return plugin.Refusedf(at, "%s has a value and options, and a rule's value is its one option", e.Key)
			}
		}
		switch {
		case e.Key == directivesKey:
			if len(e.Options) > 0 {
				return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s takes a severity and no options", e.Key)
			}
		case strings.Contains(e.Key, ".") || slices.Contains(noRule, e.Key):
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%q is not a rule, and the only setting this plugin writes is %s", e.Key, directivesKey)
		}
	}
	return nil
}

// heldMark is the member of e that holds one of the marks shown writes JavaScript for, and the mark; "" where neither
// does. It reads the decoded texts, so a mark written with an escape is found too.
func heldMark(e wire.PresetEntry) (member, mark string) {
	for i, raw := range []json.RawMessage{e.Value, e.Options} {
		var read any
		if json.Unmarshal(raw, &read) != nil {
			continue
		}
		text, err := marshal(read)
		if err != nil {
			continue
		}
		for _, m := range []string{rootMark, stylesheetMark} {
			if bytes.Contains(text, []byte(m)) {
				return []string{"value", "options"}[i], m
			}
		}
	}
	return "", ""
}

// isScalar is whether the JSON is a string or a number.
func isScalar(v json.RawMessage) bool {
	t := bytes.TrimSpace(v)
	return len(t) > 0 && (t[0] == '"' || t[0] == '-' || (t[0] >= '0' && t[0] <= '9'))
}

// valueRules are the rules the rulebook binds with a value. The read of a config cannot see the preset, and an entry
// read with a value stands as set against a preset entry that states none, so no other rule's option is read as one:
// it stays the entry's options, which differ from a preset that states none. A rule bound with a value is added here.
// no-cond-assign has no value in the rulebook yet. Any value of it then passes as set, which is safe for this rule
// because its default, except-parens, is the looser of its two options. A rule added later on that pattern needs its
// own reason.
var valueRules = []string{returnAwait, condAssign, typeSpecifierStyle}

var returnAwait = scopeMark + "typescript-eslint/return-await"

const (
	condAssign         = "no-cond-assign"
	typeSpecifierStyle = "import-x/consistent-type-specifier-style"
)

// valueOrder is each order of values this plugin holds, loosest first. Both options of return-await require await
// where it changes error handling, and in-try-catch also forbids it elsewhere; its always and never are not in it.
// always reports every assignment in a condition, except-parens not one in parentheses of its own. prefer-inline is
// the style the book forbids.
var valueOrder = map[string][]string{
	returnAwait:        {`"error-handling-correctness-only"`, `"in-try-catch"`},
	condAssign:         {`"except-parens"`, `"always"`},
	typeSpecifierStyle: {`"prefer-inline"`, `"prefer-top-level"`},
}

// Rank is the declarative rank, with the ordered values answered tighter or weaker.
func (e Eslint) Rank(req wire.RankRequest) (wire.RankResponse, error) {
	resp, err := e.Plugin.Rank(req)
	if err != nil {
		return resp, err
	}
	for i, p := range req.Pairs {
		order, ordered := valueOrder[p.Key]
		if !ordered || p.Aspect != wire.AspectValue {
			continue
		}
		want, got := slices.Index(order, string(p.Preset)), slices.Index(order, string(p.Found))
		switch {
		case want < 0 || got < 0:
		case got > want:
			resp.Words[i] = wire.Tighter
		case got < want:
			resp.Words[i] = wire.Weaker
		}
	}
	return resp, nil
}

// asValues gives back as its value the string or number option of a rule of valueRules: the preset writes a binding's
// value there.
func asValues(resp wire.EntriesResponse) wire.EntriesResponse {
	for i, e := range resp.Entries {
		if slices.Contains(valueRules, e.Key) && isScalar(e.Options) {
			resp.Entries[i].Value, resp.Entries[i].Options = e.Options, nil
		}
	}
	return resp
}

// directivesObject is the config object that holds the setting, from what the declarative writer made of its entry:
// an array of the severity alone.
func directivesObject(written json.RawMessage, at scope) (string, error) {
	var value []json.RawMessage
	if err := json.Unmarshal(written, &value); err != nil || len(value) != 1 {
		return "", plugin.Bugf("preset: %s was not written as a severity alone: %s", directivesKey, written)
	}
	return "  {\n" + at.head(at.linted()) +
		"    \"linterOptions\": {\n      \"reportUnusedDisableDirectives\": " + string(value[0]) + "\n    }\n  }", nil
}

// withDirectives adds the setting to the entries of a printed config, which holds it under linterOptions as 0, 1 or 2,
// the scale of a rule's severity. A config printed without it is left as it is.
func withDirectives(resp wire.EntriesResponse, have []wire.Result) (wire.EntriesResponse, error) {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind != wire.KindRun || have[i].Stdout == nil {
			continue
		}
		var linter struct {
			ReportUnusedDisableDirectives *int `json:"reportUnusedDisableDirectives"`
			NoInlineConfig                bool `json:"noInlineConfig"`
		}
		where := fmt.Sprintf("/have/%d/stdout", i)
		p, err := decoded(have[i].Stdout.Data)
		if err == nil {
			err = member(p.LinterOptions, &linter)
		}
		if err != nil {
			return resp, plugin.Unreadablef(where, "the printed config's linterOptions do not read: %v", err)
		}
		if linter.NoInlineConfig {
			resp.Entries = append(resp.Entries, wire.Entry{Key: noInlineKey, On: true, Severity: wire.SeverityError})
			slices.SortFunc(resp.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
		}
		n := linter.ReportUnusedDisableDirectives
		if n == nil {
			return resp, nil
		}
		e := wire.Entry{Key: directivesKey, On: *n != 0}
		switch *n {
		case 0:
		case 1:
			e.Severity = wire.SeverityWarning
		case 2:
			e.Severity = wire.SeverityError
		default:
			return resp, plugin.Unreadablef(where, "%s is %d, which is no severity", directivesKey, *n)
		}
		resp.Entries = append(resp.Entries, e)
		slices.SortFunc(resp.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
		return resp, nil
	}
	return resp, nil
}
