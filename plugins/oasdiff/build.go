package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The built file is one severity levels file for the whole run, at the root: each rule the entries ask at its level,
// and none for every other error or warning rule, so only those run. It holds no mark, because oasdiff reads no
// comment in it. A rule is on for every document or for none; what a folder or the project asks otherwise is in
// not_done. With the entry defaultsKey on, an error or warning rule that no entry names keeps its default.

const (
	builtName = "oasdiff-severity-levels.txt"
	shownName = "shown.json"
	// ownName is the file of a project's own lines, the manifest's build.own.
	ownName = "project.txt"
)

const oneFile = "the plugin writes one severity levels file for every folder"

const (
	levelNone = "none"
	levelWarn = "warn"
	levelErr  = "err"
)

func under(folder, above string) bool {
	return above == "" || folder == above || strings.HasPrefix(folder, above+"/")
}

// everywhere is whether the folders of a decision cover the whole of folder.
func everywhere(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return under(folder, f) })
}

// below are the folders under folder that a decision names, where it does not cover folder whole.
func below(folders []string, folder string) []string {
	out := []string{}
	if everywhere(folders, folder) {
		return out
	}
	for _, f := range folders {
		if under(f, folder) {
			out = append(out, f)
		}
	}
	return out
}

// out is whether rule is asked nowhere in folder: left out, or at report.
func out(req wire.BuildRequest, rule, folder string) bool {
	return slices.ContainsFunc(req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == rule && everywhere(d.Folders, folder) }) ||
		slices.ContainsFunc(req.Level, func(l wire.RuleLevel) bool {
			return l.Rule == rule && l.Level == wire.SetReport && everywhere(l.Folders, folder)
		})
}

// checkEntry refuses an entry the file cannot carry.
func checkEntry(at string, e wire.BuildEntry) error {
	switch {
	case e.Target != target:
		return plugin.Refusedf(at+"/target", "oasdiff checks one target, and %s is an entry of the %s target", e.Key, e.Target)
	case plugin.Given(e.Options) || plugin.Given(e.Value):
		return plugin.Refusedf(at, "an oasdiff rule has a level and no value or option, as given for %s", e.Key)
	case e.Key != defaultsKey && (settings{}).level(e.Key) == "":
		return plugin.Refusedf(at+"/key", "%q is no rule of oasdiff 1.45.0", e.Key)
	case !e.Off && e.Severity != wire.SeverityError && e.Severity != wire.SeverityWarning:
		return plugin.Refusedf(at+"/severity", "oasdiff breaking reports error and warning, not %q, so %s would report nothing", e.Severity, e.Key)
	}
	return nil
}

// gathering is one build as it is read.
type gathering struct {
	req wire.BuildRequest
	res wire.BuildResponse
	// levels is the level of each rule that is on; held are the rules that ask for it, and has the folders it is on in.
	levels map[string]string
	held   map[string][]string
	has    map[string][]string
	// named are the keys an entry has, on or off.
	named map[string]bool
}

func (g *gathering) miss(rule, what, why string, folders ...string) {
	g.res.NotDone = append(g.res.NotDone, wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why})
}

// entry adds one entry of a package that switches its rule on.
func (g *gathering) entry(folder string, e wire.BuildEntry) {
	var live []string
	for _, rule := range e.Rules {
		if !out(g.req, rule, folder) {
			live = append(live, rule)
		}
	}
	// An entry no rule names is on all the same.
	if len(e.Rules) > 0 && len(live) == 0 {
		return
	}
	for _, rule := range e.Rules {
		if !slices.Contains(live, rule) {
			g.miss(rule, "leave-out", e.Key+" stays on for another rule", folder)
			continue
		}
		for _, d := range g.req.LeftOut {
			if f := below(d.Folders, folder); d.Rule == rule && len(f) > 0 {
				g.miss(rule, "leave-out-folder", oneFile, f...)
			}
		}
		if len(e.Files) > 0 {
			g.miss(rule, "files", oneFile, folder)
		}
		if len(e.Exempt) > 0 {
			g.miss(rule, "exempt", oneFile, folder)
		}
	}
	if level := g.level(folder, e, live); g.levels[e.Key] != levelErr {
		g.levels[e.Key] = level
	}
	g.held[e.Key] = append(g.held[e.Key], live...)
	g.has[e.Key] = append(g.has[e.Key], folder)
}

// level is the level one entry asks in a folder: a warning where it is a trial, asks one, or each of its rules is
// given one there.
func (g *gathering) level(folder string, e wire.BuildEntry, live []string) string {
	warned := []string{}
	for _, l := range g.req.Level {
		if l.Level != wire.SetWarn || !slices.Contains(live, l.Rule) {
			continue
		}
		if everywhere(l.Folders, folder) {
			warned = append(warned, l.Rule)
		}
		if f := below(l.Folders, folder); len(f) > 0 {
			g.miss(l.Rule, "level-warn", oneFile, f...)
		}
	}
	all := len(live) > 0 && !slices.ContainsFunc(live, func(r string) bool { return !slices.Contains(warned, r) })
	if e.Trial || e.Severity == wire.SeverityWarning || all {
		return levelWarn
	}
	for _, rule := range warned {
		g.miss(rule, "level-warn", e.Key+" stays an error for another rule", folder)
	}
	return levelErr
}

// Build writes the severity levels file, and apart from it what is at report or waits for a person.
func (Oasdiff) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	g := &gathering{
		req:    req,
		res:    wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: []wire.NotDone{}},
		levels: map[string]string{}, held: map[string][]string{}, has: map[string][]string{}, named: map[string]bool{},
	}
	for i, pkg := range req.Packages {
		off := map[string]bool{}
		for j, e := range pkg.Entries {
			if err := checkEntry(fmt.Sprintf("/packages/%d/entries/%d", i, j), e); err != nil {
				return wire.BuildResponse{}, err
			}
			off[e.Key] = off[e.Key] || e.Off
			g.named[e.Key] = true
		}
		for _, e := range pkg.Entries {
			// A package that switches a rule off asks for it nowhere in it.
			if !off[e.Key] {
				g.entry(pkg.Folder, e)
			}
		}
	}
	// A rule on for one package is reported in the others too.
	for _, key := range sortedKeys(g.held) {
		rules := slices.Clone(g.held[key])
		slices.Sort(rules)
		for _, pkg := range req.Packages {
			if slices.Contains(g.has[key], pkg.Folder) {
				continue
			}
			for _, rule := range slices.Compact(rules) {
				g.miss(rule, "exempt", oneFile+", so "+key+" is reported in this folder too", pkg.Folder)
			}
		}
	}
	for _, c := range req.Changed {
		g.miss(c.Rule, "change", "an oasdiff rule has a level and nothing else to change", c.Folders...)
	}
	if err := g.own(req.Own); err != nil {
		return wire.BuildResponse{}, err
	}
	g.lost()
	g.res.Files = append(g.res.Files, wire.BuiltFile{Path: builtName, Text: g.write(), Role: wire.RoleBuilt})
	if err := g.shown(); err != nil {
		return wire.BuildResponse{}, err
	}
	return g.res, nil
}

// own lays the project's own lines over the levels: its level wins, rule by rule. Its file is read as a severity
// levels file is, and a refusal is of it.
func (g *gathering) own(files []wire.File) error {
	if len(files) > 1 {
		return plugin.Refusedf("/own/1", "the plugin reads one file of the project's own lines, %s", ownName)
	}
	for _, f := range files {
		s := settings{name: f.Path, text: f.Data.Text(), levels: map[string]string{}}
		if err := s.parse("/own/0"); err != nil {
			var refused *wire.Error
			if errors.As(err, &refused) {
				return plugin.Refusedf("/own/0", "%s", refused.Message)
			}
			return err
		}
		maps.Copy(g.levels, s.levels)
	}
	return nil
}

// write is the severity levels file: oasdiff reads a rule and a level on each line, and no other line.
func (g *gathering) write() string {
	var text strings.Builder
	for _, r := range slices.Sorted(slices.Values(slices.Concat(errorRules, warnRules, infoRules))) {
		level, on := g.levels[r]
		if !on {
			// With the entry on, every info rule has a line too, by which the file shows it.
			if slices.Contains(infoRules, r) && g.levels[defaultsKey] == "" {
				continue
			}
			level = g.unasked(r)
		}
		text.WriteString(r + " " + level + "\n")
	}
	return text.String()
}

// shown writes what is at report or waits for a person, which oasdiff is not given.
func (g *gathering) shown() error {
	var report []wire.RuleLevel
	for _, l := range g.req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	if len(report)+len(g.req.Shown) == 0 {
		return nil
	}
	b, err := json.MarshalIndent(struct {
		Report []wire.RuleLevel  `json:"report"`
		Shown  []wire.RuleChange `json:"shown"`
	}{report, g.req.Shown}, "", "  ")
	if err != nil {
		return err
	}
	g.res.Files = append(g.res.Files, wire.BuiltFile{Path: shownName, Text: string(b) + "\n", Role: wire.RoleShown})
	return nil
}
