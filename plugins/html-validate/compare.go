package main

import (
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare holds what html-validate printed of the project's config, which is what the plugin's own plan for that config
// gave, against each package's entries. A print holds what is in effect and no line of a file, so an answer names the
// config file with line 0. A known difference is a line. What cannot be told is said with the reason, never left out.
func (h HTMLValidate) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out, unseen, err := h.compared(req)
	bareValues(out.Lines)
	out.Unseen = unseen
	return out, err
}

// compared is Compare with what was read and cannot be seen whole apart: it ends no check, and no rule reads covered
// beside it.
func (h HTMLValidate) compared(req wire.CompareRequest) (out wire.CompareResponse, unseen []wire.Unread, err error) {
	out = wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	if len(req.Own) == 0 {
		return out, nil, nil
	}
	// no rc file is read then, so nothing one of them says is an answer
	if flat := flatConfig(req.Own); flat != "" {
		return out, []wire.Unread{{File: flat, Why: "html-validate reads this flat config and no rc file, and a flat config is not compared"}}, nil
	}
	own := req.Own[0]
	// Plan prints no config below the root, and without root: true the lines of a folder above would join it
	if path.Dir(own.Path) != "." {
		return out, []wire.Unread{{File: own.Path, Why: "this plugin reads no config below the project's root, where the lines of a folder above may join it"}}, nil
	}
	unread := func(file, why string) {
		out.Unread = append(out.Unread, wire.Unread{File: file, Why: why})
	}
	// the plan prints the first config alone
	for _, other := range req.Own[1:] {
		unseen = append(unseen, wire.Unread{File: other.Path, Why: "html-validate merges " + other.Path + " with " + own.Path + ", and " + own.Path + " alone was compared"})
	}
	// where html-validate takes a second file, a rule the first does not state may be set there
	joined := len(unseen) > 0
	if _, run := plugin.LastRun(req.Results); run == nil {
		unread(own.Path, "no print of this config was handed over")
		return out, unseen, nil
	}
	data := own.Data
	got, err := h.Entries(wire.EntriesRequest{Gathered: wire.Gathered{
		ToolVersion: req.ToolVersion,
		Config:      []wire.Config{{Path: own.Path, Data: &data}},
		Have:        req.Results,
	}, Target: "source"})
	if err != nil {
		unread(own.Path, err.Error())
		return out, unseen, nil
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
					_, stated := have[ours.Key]
					probe := path.Join(path.Dir(own.Path), probeName)
					switch {
					case !stated:
					case (pkg.Folder == "" || strings.HasPrefix(probe, pkg.Folder+"/")) && inScope(ours.Files, ours.Exempt, probe):
						looser := true
						for _, rule := range ours.Rules {
							out.Lines = append(out.Lines, wire.CompareLine{File: own.Path, Rule: rule, Folders: folders, Verdict: wire.VerdictWeaker, Looser: &looser,
								Ours: shownEntry(ours.Severity, ours.Options), Theirs: shownEntry("off", theirs.Options)})
						}
						continue
					default:
						unseen = append(unseen, wire.Unread{File: own.Path, Why: pkg.Folder + ": no file of the scope of " + ours.Key + " was looked at, so whether it holds there is not known"})
						continue
					}
				}
				if _, stated := have[ours.Key]; joined && !stated {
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
			line := wire.CompareLine{File: own.Path, Folders: folders, Verdict: wire.VerdictCovered,
				Ours: shownEntry(ours.Severity, ours.Options), Theirs: shownEntry(theirs.Severity, theirs.Options)}
			switch {
			case looser:
				line.Looser, line.Verdict = &looser, wire.VerdictWeaker
			case !same:
				// A difference with no direction.
				line.Verdict = wire.VerdictWeaker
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
	keys, ownPlugin := notFollowed(own.Path, own.Data.Text())
	for _, key := range keys {
		unseen = append(unseen, wire.Unread{File: own.Path, Why: "the config holds " + key + ", which is not followed, so some file may be checked otherwise"})
	}
	if len(unseen) > 0 {
		out.Lines = slices.DeleteFunc(out.Lines, func(l wire.CompareLine) bool { return l.Verdict == wire.VerdictCovered })
	}
	// A plugin of the project's own may stand in for any plugin's rules; a core rule is not its to change.
	if ownPlugin {
		prefixed := func(rule string) bool { return strings.Contains(rule, "/") }
		if slices.ContainsFunc(out.Lines, func(l wire.CompareLine) bool { return prefixed(l.Rule) }) {
			unseen = append(unseen, wire.Unread{File: own.Path, Why: "the config loads a plugin from a file of its own, so a plugin's rule may not be the one ours names"})
			out.Lines = slices.DeleteFunc(out.Lines, func(l wire.CompareLine) bool { return l.Verdict == wire.VerdictCovered && prefixed(l.Rule) })
		}
	}
	return out, unseen, nil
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
