package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	// anyRef is the one option of the plugin, of unpinned-uses: the paths a workflow may use at any ref.
	anyRef   = "any-ref"
	unpinned = "unpinned-uses"
)

// remapped is the severity the config writes for an entry's. An error is what a finding is without one.
var remapped = map[wire.Severity]string{wire.SeverityError: "", wire.SeverityWarning: "low", wire.SeverityInfo: "informational"}

// Preset writes zizmor.yml from the entries: an entry off disables its audit, a severity under error remaps it, and
// the any-ref list of unpinned-uses becomes its policies.
func (Zizmor) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	rules := map[string]any{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if _, twice := rules[e.Key]; twice {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s has two entries", e.Key)
		}
		r, err := written(e, at)
		if err != nil {
			return wire.PresetResponse{}, err
		}
		rules[e.Key] = r
	}
	text, err := encoded(map[string]any{"rules": rules})
	if err != nil {
		return wire.PresetResponse{}, err
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: placedName, Text: text}}}, nil
}

// written is the config's rule of one entry.
func written(e wire.PresetEntry, at string) (map[string]any, error) {
	if _, ok := slices.BinarySearch(audits, e.Key); !ok {
		return nil, plugin.Refusedf(at+"/key", "zizmor 1.32.0 has no audit %q", e.Key)
	}
	if given(e.Value) {
		return nil, plugin.Refusedf(at+"/value", "a zizmor entry takes no value: an ignore is the project's own, and %s has one", e.Key)
	}
	paths, err := listed(e, at+"/options")
	if err != nil {
		return nil, err
	}
	r := map[string]any{}
	if e.Off {
		r["disable"] = true
		return r, nil
	}
	severity, ok := remapped[e.Severity]
	if !ok {
		return nil, plugin.Refusedf(at+"/severity", "%q is not a severity", e.Severity)
	}
	if severity != "" {
		r["remap"] = map[string]any{"severity": severity}
	}
	// The strict form is written too, so that it is not left to the tool's default.
	if e.Key == unpinned {
		policies := map[string]string{"*": "hash-pin"}
		for _, p := range paths {
			policies[p] = "ref-pin"
		}
		r["config"] = map[string]any{"policies": policies}
	}
	return r, nil
}

// listed is the entry's any-ref list. No options, no list and an empty list are the strict form.
func listed(e wire.PresetEntry, at string) ([]string, error) {
	if !given(e.Options) {
		return nil, nil
	}
	var options map[string][]*string
	if err := json.Unmarshal([]byte(e.Options), &options); err != nil {
		return nil, plugin.Refusedf(at, "the options of %s are an object that holds a list of paths under %s", e.Key, anyRef)
	}
	for name := range options {
		if name != anyRef || e.Key != unpinned {
			return nil, plugin.Refusedf(at, "%s has no option %q", e.Key, name)
		}
	}
	out := []string{}
	seen := map[string]bool{}
	for i, p := range options[anyRef] {
		at := fmt.Sprintf("%s/%s/%d", at, anyRef, i)
		if p == nil {
			return nil, plugin.Refusedf(at, "a path is empty")
		}
		if why := noExactPath(*p); why != "" {
			return nil, plugin.Refusedf(at, "%q %s: a path is owner/repository/path to one workflow or action", *p, why)
		}
		// GitHub reads an owner and a repository in any case.
		if folded := strings.ToLower(*p); seen[folded] {
			return nil, plugin.Refusedf(at, "%q is listed twice", *p)
		} else {
			seen[folded] = true
		}
		out = append(out, *p)
	}
	return out, nil
}

// noExactPath is why a line is not the path of one workflow or action, or "".
func noExactPath(p string) string {
	switch {
	case p == "":
		return "is empty"
	case strings.Contains(p, "*"):
		return "has a wildcard"
	case strings.Contains(p, "@"):
		return "names a ref"
	case strings.ContainsFunc(p, func(r rune) bool { return r <= ' ' || r > '~' || r == '\\' }):
		return "has a character no such path has"
	}
	parts := strings.Split(p, "/")
	switch {
	case slices.ContainsFunc(parts, func(s string) bool { return s == "" || s == "." || s == ".." }):
		return "has an empty or a dot segment"
	case len(parts) == 1:
		return "is an owner alone"
	case len(parts) == 2:
		return "is a repository alone"
	}
	return ""
}

// Merge merges the project's own config into the preset, after the entries the request holds have taken their keys'
// places. The project wins, and what it switches off or lets through is named in a note.
func (Zizmor) Merge(req wire.MergeRequest) (wire.MergeResponse, error) {
	base, err := presetRules(req.Preset)
	if err != nil {
		return wire.MergeResponse{}, err
	}
	filled := map[string]bool{}
	for i, e := range req.Entries {
		if filled[e.Key] {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/key", i), "%s has two entries", e.Key)
		}
		filled[e.Key] = true
		r, err := written(e, fmt.Sprintf("/entries/%d", i))
		if err != nil {
			return wire.MergeResponse{}, err
		}
		base[e.Key] = r
	}
	under, err := encoded(map[string]any{"rules": base})
	if err != nil {
		return wire.MergeResponse{}, err
	}
	over, notes, err := projectConfig(req.Project, base)
	if err != nil {
		return wire.MergeResponse{}, err
	}
	out, err := declarative.Merge([]byte(under), over, nil)
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	if _, _, err := readConfig([]wire.Config{{Path: placedName, Data: &wire.Bytes{Data: out}}}); err != nil {
		return wire.MergeResponse{}, err
	}
	return wire.MergeResponse{Merged: true, Files: []wire.PresetFile{{Path: placedName, Text: string(out)}}, Notes: notes}, nil
}

func presetRules(preset []wire.File) (map[string]any, error) {
	at := slices.IndexFunc(preset, func(f wire.File) bool { return f.Path == placedName })
	if at < 0 {
		return nil, plugin.Refusedf("/preset", "the preset holds no %s", placedName)
	}
	var f struct {
		Rules map[string]any `json:"rules"`
	}
	if err := json.Unmarshal(preset[at].Data.Raw(), &f); err != nil || f.Rules == nil {
		return nil, plugin.Refusedf(fmt.Sprintf("/preset/%d", at), "the preset is not the one this plugin writes")
	}
	return f.Rules, nil
}

// projectConfig is the project's config as JSON, {} for none, with the notes of what it loosens.
func projectConfig(project []wire.File, base map[string]any) ([]byte, []string, error) {
	if len(project) == 0 {
		return []byte("{}"), nil, nil
	}
	if len(project) > 1 || project[0].Path != placedName {
		return nil, nil, plugin.Refusedf("/project", "the project's file is sent once, at %s", placedName)
	}
	raw := project[0].Data.Raw()
	_, f, err := readConfig([]wire.Config{{Path: placedName, Data: &wire.Bytes{Data: raw}}})
	if err != nil {
		return nil, nil, err
	}
	var tree map[string]any
	if err := yaml.NewDecoder(bytes.NewReader(raw)).Decode(&tree); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, plugin.Refusedf("/project/0", "the file did not read")
	}
	if tree == nil {
		return []byte("{}"), nil, nil
	}
	dropNulls(tree)
	out, err := encoded(tree)
	if err != nil {
		return nil, nil, err
	}
	return []byte(out), loosened(f, base), nil
}

// dropNulls takes out each member that says null, which would else take the preset's member away without a word.
func dropNulls(m map[string]any) {
	for k, v := range m {
		if v == nil {
			delete(m, k)
		} else if under, ok := v.(map[string]any); ok {
			dropNulls(under)
		}
	}
}

func loosened(f file, base map[string]any) []string {
	var notes []string
	for _, id := range audits {
		r := f.Rules[id]
		if s := r.Remap.Severity; s != "" && rank(severities[s]) < rank(severityIn(base[id])) {
			notes = append(notes, id+": the project's file ranks the audit's findings lower")
		}
		if r.Disable {
			notes = append(notes, id+": the project's file switches the audit off")
		}
		if len(r.Ignore) > 0 {
			notes = append(notes, fmt.Sprintf("%s: the project's file ignores %d places", id, len(r.Ignore)))
		}
		policies, _ := r.Config["policies"].(map[string]any)
		switch all, named := policies["*"]; {
		case named && all != "hash-pin":
			notes = append(notes, id+": the project's file lets everything through by less than a hash")
		// Any setting of an audit's config may let more through, as days of dependabot-cooldown does.
		case len(r.Config) > 0:
			notes = append(notes, id+": the project's file says what is let through")
		}
	}
	return notes
}

// severityIn is the severity the preset's rule of an audit gives its findings: an error without a remap.
func severityIn(presetRule any) wire.Severity {
	r, _ := presetRule.(map[string]any)
	remap, _ := r["remap"].(map[string]any)
	name, _ := remap["severity"].(string)
	if s, ok := severities[name]; ok {
		return s
	}
	return wire.SeverityError
}

func rank(s wire.Severity) int {
	return slices.Index([]wire.Severity{wire.SeverityInfo, wire.SeverityWarning, wire.SeverityError}, s)
}

func encoded(v any) (string, error) {
	out, err := json.Marshal(v)
	if err != nil {
		return "", plugin.Refusedf("/project/0", "the file cannot be written as JSON: %v", err)
	}
	return string(out) + "\n", nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
