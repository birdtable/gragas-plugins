package main

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// listRules are the rules that take several strings after the severity, so a binding may state them as a list: in
// value, or in options where the rulebook's format lets options be a list. A list given to any other rule is refused,
// since this plugin cannot tell one option that is a list from several options.
var listRules = []string{
	scopeMark + "eslint-community/eslint-comments/no-restricted-disable",
	"no-restricted-globals",
	"no-restricted-imports",
	"no-restricted-syntax",
	scopeMark + "typescript-eslint/no-restricted-imports",
}

// stated is what an entry states in value or options, "" where it states none.
func stated(v wire.Value) string {
	if s := string(v); s != "null" {
		return s
	}
	return ""
}

// listOf is the list an entry of listRules states, and whether it states one, in value or in options.
func listOf(e wire.PresetEntry) (json.RawMessage, string, bool) {
	for _, m := range []struct {
		name string
		v    wire.Value
	}{{"value", e.Value}, {"options", e.Options}} {
		if s := stated(m.v); s != "" && s[0] == '[' && slices.Contains(listRules, e.Key) {
			return json.RawMessage(s), m.name, true
		}
	}
	return nil, "", false
}

// refuseList refuses a list of a rule of listRules that this plugin does not write: one beside another value or
// options, one on a rule switched off, one that holds anything but strings, and one shorter than two, since a rule
// with one string states it as a string value and reads back as one. A list of any other rule is refused as before.
func refuseList(i int, e wire.PresetEntry) error {
	list, member, ok := listOf(e)
	if !ok {
		return nil
	}
	at := fmt.Sprintf("/entries/%d/%s", i, member)
	var names []string
	switch {
	case stated(e.Value) != "" && stated(e.Options) != "":
		return plugin.Refusedf(at, "%s has a value and options, and a list stands alone", e.Key)
	case e.Off:
		return plugin.Refusedf(at, "%s is off, and takes no list", e.Key)
	case json.Unmarshal(list, &names) != nil || slices.Contains(names, ""):
		return plugin.Refusedf(at, "the list %s of %s is not written by this plugin: each of its members is a string that is not empty", list, e.Key)
	case len(names) < 2:
		return plugin.Refusedf(at, "the list %s of %s holds fewer than two strings: state one string as a string value", list, e.Key)
	}
	return nil
}

// appendList writes the strings of a list after the severity of the rule as the declarative writer wrote it.
func appendList(written, list json.RawMessage) (json.RawMessage, error) {
	var rule, names []json.RawMessage
	if err := json.Unmarshal(written, &rule); err != nil || len(rule) != 1 {
		return nil, plugin.Bugf("preset: a rule with a list was not written as a severity alone: %s", written)
	}
	if err := json.Unmarshal(list, &names); err != nil {
		return nil, plugin.Bugf("preset: a list does not read: %v", err)
	}
	return marshal(append(rule, names...))
}

// asList reads the arguments a printed config gives a rule of listRules where each is a string: several are the
// entry's value as a list, and one is its value.
func asList(e wire.Entry, args []json.RawMessage) (wire.Entry, error) {
	if !slices.Contains(listRules, e.Key) || len(args) == 0 {
		return e, nil
	}
	for _, a := range args {
		if len(a) == 0 || a[0] != '"' {
			return e, nil
		}
	}
	if len(args) == 1 {
		e.Value, e.Options = wire.Value(args[0]), nil
		return e, nil
	}
	v, err := marshal(args)
	e.Value, e.Options = wire.Value(v), nil
	return e, err
}
