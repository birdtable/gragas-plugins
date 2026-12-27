package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// builtName is the config Build writes, the one the manifest's setting names.
const builtName = "actionlint.yaml"

// config is what Build writes: the two settings that are a project's own. It has no ignore patterns, which would
// take a finding of any kind away, and no label that matches any name, which would silence runner-label.
type config struct {
	SelfHostedRunner *runners  `json:"self-hosted-runner,omitempty"`
	ConfigVariables  *[]string `json:"config-variables,omitempty"`
}

type runners struct {
	Labels []string `json:"labels"`
}

// Build writes actionlint.yaml with the runner labels and config variables of the project's own file. actionlint's
// config turns no kind off and sets no severity, so what asks for either is not done.
func (Actionlint) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	notDone, err := undone(req)
	if err != nil {
		return wire.BuildResponse{}, err
	}
	var own config
	if len(req.Own) > 1 {
		return wire.BuildResponse{}, plugin.Refusedf("/own", "actionlint reads one config, and %d files of the project's own were sent", len(req.Own))
	}
	if len(req.Own) == 1 {
		f, err := decodeConfig(req.Own[0].Data.Text())
		if err != nil {
			return wire.BuildResponse{}, plugin.Refusedf("/own/0", "actionlint would not load the config: %v", err)
		}
		if labels := slices.DeleteFunc(f.SelfHostedRunner.Labels, anyName); len(labels) > 0 {
			own.SelfHostedRunner = &runners{labels}
		}
		// An empty list allows no variable, so it is kept.
		if f.ConfigVariables != nil {
			own.ConfigVariables = &f.ConfigVariables
		}
	}
	text, err := json.Marshal(own)
	if err != nil {
		return wire.BuildResponse{}, plugin.Bugf("the config did not encode: %v", err)
	}
	return wire.BuildResponse{Files: []wire.BuiltFile{{Path: builtName, Text: string(text) + "\n", Role: wire.RoleBuilt}},
		Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: notDone}, nil
}

// anyName reports a runner label that matches any name. actionlint matches a label as a pattern of path.Match, so
// one that takes two names with nothing in common takes whatever a workflow asks for.
func anyName(label string) bool {
	one, _ := path.Match(label, "q")
	other, _ := path.Match(label, "gragas-9.probe_label")
	return one && other
}

// undone checks the entries and lists what of the request no config of actionlint can do.
func undone(req wire.BuildRequest) ([]wire.NotDone, error) {
	out := []wire.NotDone{}
	for i, pkg := range req.Packages {
		in := func(folders []string) bool { return len(folders) == 0 || slices.Contains(folders, pkg.Folder) }
		for j, e := range pkg.Entries {
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			if err := check(e.PresetEntry, at); err != nil {
				return nil, err
			}
			no := func(rule, what, why string) {
				out = append(out, wire.NotDone{Rule: rule, What: what, Folders: []string{pkg.Folder}, Why: why})
			}
			for _, r := range e.Rules {
				if e.Off && !slices.Contains(external, e.Key) || slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == r && in(d.Folders) }) ||
					slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return l.Rule == r && l.Level == wire.SetReport && in(l.Folders) }) {
					no(r, "leave-out", "actionlint has no setting that turns "+e.Key+" off")
				}
				if e.Trial || !e.Off && e.Severity != wire.SeverityError || slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool { return l.Rule == r && l.Level == wire.SetWarn && in(l.Folders) }) {
					no(r, "level", "every problem actionlint reports is an error")
				}
				if len(e.Exempt) > 0 {
					no(r, "exempt", "an ignore pattern takes a finding of any kind away, so none is written for "+e.Key)
				}
				if slices.ContainsFunc(req.Changed, func(c wire.RuleChange) bool { return c.Rule == r && in(c.Folders) }) {
					no(r, "value", "an actionlint kind takes no value from a project")
				}
			}
		}
	}
	return out, nil
}

// check refuses an entry that is no kind of the release, that turns on a kind the run turns off, or that asks a value.
func check(e wire.PresetEntry, at string) error {
	if _, ok := slices.BinarySearch(kinds, e.Key); !ok {
		return plugin.Refusedf(at+"/key", "actionlint 1.7.12 has no kind %q", e.Key)
	}
	if !e.Off && slices.Contains(external, e.Key) {
		return plugin.Refusedf(at+"/key", "the run turns %s off, so it cannot be turned on", e.Key)
	}
	if v := strings.TrimSpace(string(e.Value)); v != "" && v != "null" {
		return plugin.Refusedf(at+"/value", "an actionlint entry takes no value, and %s has one", e.Key)
	}
	if o := strings.TrimSpace(string(e.Options)); o != "" && o != "null" {
		return plugin.Refusedf(at+"/options", "%s has no options", e.Key)
	}
	return nil
}
