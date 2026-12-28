package main

import (
	"encoding/json"
	"maps"
	"reflect"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare holds what html-validate printed of the project's config, which is what the plugin's own plan for that config
// gave, against each package's entries. A print holds what is in effect and no line of a file, so an answer names the
// config file with line 0. What cannot be told is unread with the reason, never left out.
func (h HTMLValidate) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	if len(req.Own) == 0 {
		return out, nil
	}
	own := req.Own[0]
	unread := func(file, why string) {
		out.Unread = append(out.Unread, wire.Unread{File: file, Why: why})
	}
	// the plan prints the first config alone
	for _, other := range req.Own[1:] {
		unread(other.Path, "one config is read, and "+own.Path+" was compared")
	}
	if lastRun(req.Results) == nil {
		unread(own.Path, "no print of this config was handed over")
		return out, nil
	}
	data := own.Data
	got, err := h.Entries(wire.EntriesRequest{Gathered: wire.Gathered{
		ToolVersion: req.ToolVersion,
		Config:      []wire.Config{{Path: own.Path, Data: &data}},
		Have:        req.Results,
	}, Target: "source"})
	if err != nil {
		unread(own.Path, err.Error())
		return out, nil
	}
	have := map[string]wire.Entry{}
	for _, e := range got.Entries {
		have[e.Key] = e
	}
	for _, pkg := range req.Packages {
		folders := []string{pkg.Folder}
		asked := map[string]bool{}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			theirs := have[ours.Key]
			if !theirs.On {
				if len(ours.Files) > 0 || len(ours.Exempt) > 0 {
					unread(own.Path, pkg.Folder+": the config printed is for one file, and "+ours.Key+" does not hold in every file")
					continue
				}
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders})
				}
				continue
			}
			warns := ours.Trial || ours.Severity == wire.SeverityWarning
			looser := !warns && theirs.Severity == wire.SeverityWarning
			// An option may loosen or tighten a rule, and which is not known here.
			same := reflect.DeepEqual(decoded(ours.Options), decoded(theirs.Options))
			if !same && !looser {
				unread(own.Path, pkg.Folder+": the setting of "+ours.Key+" differs, and it is not known which is stricter")
				continue
			}
			line := wire.CompareLine{File: own.Path, Folders: folders, Verdict: wire.VerdictCovered,
				Ours: shownEntry(ours.Severity, ours.Options), Theirs: shownEntry(theirs.Severity, theirs.Options)}
			switch {
			case looser:
				line.Looser, line.Verdict = &looser, wire.VerdictWeaker
			case warns && theirs.Severity != wire.SeverityWarning:
				stricter := false
				line.Looser, line.Verdict = &stricter, wire.VerdictStricter
			}
			for _, rule := range ours.Rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(have)) {
			if theirs := have[key]; theirs.On && !asked[key] {
				out.Lines = append(out.Lines, wire.CompareLine{File: own.Path, Folders: folders, Verdict: wire.VerdictExtra,
					Theirs: shownEntry(theirs.Severity, theirs.Options)})
			}
		}
	}
	return out, nil
}

// decoded is a setting's options, an empty object where it has none.
func decoded(options wire.Value) any {
	var out any = map[string]any{}
	if len(options) > 0 && json.Unmarshal(options, &out) != nil {
		return string(options)
	}
	return out
}

func shownEntry(severity wire.Severity, options wire.Value) wire.Value {
	out := map[string]any{}
	if severity != "" {
		out["severity"] = severity
	}
	if len(options) > 0 {
		out["options"] = json.RawMessage(options)
	}
	// every member is JSON already
	data, _ := json.Marshal(out)
	return data
}
