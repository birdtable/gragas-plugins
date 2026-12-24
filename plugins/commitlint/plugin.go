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

// Commitlint provides plan, entries and preset.
type Commitlint struct{ plugin.Unsupported }

const (
	program    = "commitlint"
	entry      = "body-empty"
	presetName = ".commitlintrc.json"
)

// Plan is one round: commitlint prints the config it resolves over the project's config files. It reads no
// commit message and no git history for it.
func (Commitlint) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if req.For != wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin reads a config and lints nothing")
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{"--print-config=json", "--cwd", "{scratch}"}}
	for i, c := range req.Config {
		if c.Data == nil {
			continue
		}
		if why := unread(c.Path, c.Data.Data); why != "" {
			return wire.PlanResponse{}, plugin.Unreadablef(fmt.Sprintf("/body/config/%d", i), "%s: %s", c.Path, why)
		}
		if plugin.RefuseUnsafePath(0, c.Path) != nil {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/body/config/%d", i), "the config %q is not a plain relative path inside the project", c.Path)
		}
		run.Place = append(run.Place, wire.File{Path: c.Path, Data: *c.Data})
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// unread says why a config file is not handed to commitlint, empty where it is. No code of the project's is
// loaded: a config is read as JSON alone, and it names packages alone, never a file.
func unread(name string, data []byte) string {
	switch path.Base(name) {
	case ".commitlintrc", ".commitlintrc.json", "package.json":
	default:
		return "only .commitlintrc, .commitlintrc.json and package.json are read: a script is code, and YAML is not read"
	}
	var doc map[string]json.RawMessage
	if json.Unmarshal(data, &doc) != nil {
		return "it is not a JSON object"
	}
	if path.Base(name) == "package.json" {
		own, ok := doc["commitlint"]
		if !ok {
			return ""
		}
		doc = nil
		if json.Unmarshal(own, &doc) != nil {
			return "its commitlint key is not a JSON object"
		}
	}
	for _, key := range []string{"extends", "plugins", "parserPreset", "formatter"} {
		raw, ok := doc[key]
		if !ok {
			continue
		}
		var names []string
		var one string
		switch {
		case json.Unmarshal(raw, &one) == nil:
			names = []string{one}
		case json.Unmarshal(raw, &names) != nil:
			return key + " is not a package's name or a list of them"
		}
		for _, n := range names {
			if strings.HasPrefix(n, ".") || strings.HasPrefix(n, "/") || strings.Contains(n, `\`) {
				return key + " names a file, which would be run"
			}
		}
	}
	return ""
}

// resolved reads the rules commitlint printed: name to [level, "always" or "never", value], the last two optional.
func resolved(out []byte) (map[string][]json.RawMessage, error) {
	var doc struct {
		Rules map[string][]json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(out, &doc); err != nil {
		return nil, err
	}
	if doc.Rules == nil {
		return nil, fmt.Errorf("the document holds no rules")
	}
	return doc.Rules, nil
}

// entryOf is one rule as an entry. Level 0 is off, 1 a warning, 2 an error; the value is "always" or "never".
func entryOf(name string, rule []json.RawMessage) (wire.Entry, error) {
	e := wire.Entry{Key: name}
	var level int
	if len(rule) == 0 || json.Unmarshal(rule[0], &level) != nil || level < 0 || level > 2 {
		return e, fmt.Errorf("the rule %s has no level of 0, 1 or 2", name)
	}
	if level == 0 {
		return e, nil
	}
	e.On, e.Severity = true, wire.SeverityError
	if level == 1 {
		e.Severity = wire.SeverityWarning
	}
	// The value is the rest of the rule, as the book writes it: ["never"], or ["always", 72].
	rest := rule[1:]
	if len(rest) == 0 {
		rest = []json.RawMessage{json.RawMessage(`"always"`)}
	}
	value, err := json.Marshal(rest)
	e.Value = wire.Value(value)
	return e, err
}

// Entries are the rules of the resolved config, sorted by name, and body-empty as off where no config names it.
// A run that did not exit 0 or printed something else is unreadable, never a config with every rule off.
func (Commitlint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	var run *wire.Result
	for i := range req.Have {
		if req.Have[i].Kind == wire.KindRun {
			run = &req.Have[i]
		}
	}
	if run == nil || run.Exit == nil || *run.Exit != 0 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "commitlint did not print its config")
	}
	rules, err := resolved([]byte(strings.TrimSpace(run.Stdout.Text())))
	if err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "commitlint's printed config is not read: %v", err)
	}
	if _, ok := rules[entry]; !ok {
		rules[entry] = []json.RawMessage{json.RawMessage("0")}
	}
	out := []wire.Entry{}
	for _, name := range slices.Sorted(maps.Keys(rules)) {
		e, err := entryOf(name, rules[name])
		if err != nil {
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%v", err)
		}
		out = append(out, e)
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// Preset writes .commitlintrc.json with body-empty, its level from the entry's severity and the rest of the rule
// from the entry's value, which the book gives.
func (Commitlint) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	var level int
	var rule string
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if e.Key != entry {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no rule this plugin writes: it writes %s alone", e.Key, entry)
		}
		if given(e.Options) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "%s takes no option", e.Key)
		}
		if e.Off {
			continue
		}
		var value []any
		if json.Unmarshal([]byte(e.Value), &value) != nil || len(value) == 0 || (value[0] != "never" && value[0] != "always") {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "%s needs a value as [\"never\"] or [\"always\"]", e.Key)
		}
		this, err := json.Marshal(value)
		if err != nil {
			return wire.PresetResponse{}, plugin.Bugf("the value of %s: %v", e.Key, err)
		}
		if rule != "" && rule != string(this) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "%s is bound twice with two values", e.Key)
		}
		rule = string(this)
		if e.Severity == wire.SeverityWarning {
			level = max(level, 1)
		} else {
			level = 2
		}
	}
	if level == 0 {
		return wire.PresetResponse{Files: []wire.PresetFile{}}, nil
	}
	text := fmt.Sprintf("{\n  \"rules\": {\n    %q: [%d, %s\n  }\n}\n", entry, level, rule[1:])
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: text}}}, nil
}
