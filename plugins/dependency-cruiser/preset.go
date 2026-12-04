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

// rule is one forbidden rule as .dependency-cruiser.json holds it, its members in the order the tool's own
// documentation writes them (doc/rules-reference.md).
type rule struct {
	Name     string          `json:"name"`
	Severity string          `json:"severity,omitempty"`
	From     json.RawMessage `json:"from"`
	To       json.RawMessage `json:"to"`
}

// levels is the tool's word for each rulebook severity, as the adapter's severities list them.
var levels = map[wire.Severity]string{wire.SeverityError: "error", wire.SeverityWarning: "warn", wire.SeverityInfo: "info"}

// writeRules writes the items of the list forbidden. The SDK's list placement writes a list of bare keys, and
// dependency-cruiser's forbidden is a list of mappings, so the declarative preset's file is a list of the names it
// ships, in its order: which entries ship stays the declarative writer's rule, and its notes stand. This puts in place
// of each name the rule the first entry of that key states, in the declarative writer's order of rule and target, with
// its severity, its from and its to; a trial entry is at warn, the tool's warning level, and a severity that is none of
// the tool's levels is written as none, as the declarative notes say.
func writeRules(text string, entries []wire.PresetEntry) (string, error) {
	head, body, ok := strings.Cut(text, "\n")
	if !ok || !strings.HasPrefix(head, "// ") {
		return "", plugin.Bugf("the declarative preset has no mark line: %q", text)
	}
	var shipped struct {
		Forbidden []string `json:"forbidden"`
	}
	if err := json.Unmarshal([]byte(body), &shipped); err != nil {
		return "", plugin.Bugf("the declarative preset does not read as a list of names: %v", err)
	}
	rules := []rule{}
	for _, name := range shipped.Forbidden {
		i := firstOf(entries, name)
		if i < 0 {
			return "", plugin.Bugf("the declarative preset ships %q, which no entry names", name)
		}
		e := entries[i]
		if v := bytes.TrimSpace(e.Value); len(v) == 0 || string(v) == "null" {
			return "", plugin.Refusedf(fmt.Sprintf("/entries/%d/value", i), "the rule %q has no value: a dependency-cruiser rule's value is its to, the dependencies it forbids, and the tool refuses a forbidden rule with none", e.Key)
		}
		r := rule{Name: e.Key, Severity: levels[e.Severity], From: e.Options, To: e.Value}
		if e.Trial {
			r.Severity = "warn"
		}
		rules = append(rules, r)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(struct {
		Forbidden []rule `json:"forbidden"`
	}{rules}); err != nil {
		return "", plugin.Bugf("the preset does not write: %v", err)
	}
	return head + "\n" + b.String(), nil
}

// firstOf is the index of the entry of the key, on the source target, that the declarative writer takes first: the
// least rule, then the least target. -1 where none is.
func firstOf(entries []wire.PresetEntry, key string) int {
	var idx []int
	for i, e := range entries {
		if e.Key == key && e.Target == "source" {
			idx = append(idx, i)
		}
	}
	if len(idx) == 0 {
		return -1
	}
	return slices.MinFunc(idx, func(a, b int) int {
		if c := strings.Compare(firstRule(entries[a]), firstRule(entries[b])); c != 0 {
			return c
		}
		return a - b
	})
}

func firstRule(e wire.PresetEntry) string {
	if len(e.Rules) == 0 {
		return ""
	}
	return e.Rules[0]
}
