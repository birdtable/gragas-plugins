package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"golang.org/x/mod/module"
)

// What go vet cannot do, said of each rule that asks it.
const (
	noLevel = "go vet fails a run on every finding"
	noQuiet = "go vet has no level that reports without failing, so the analyzer does not run"
	staysOn = "one go vet run takes the whole repository, and the analyzer stays on for another rule or folder"
	noGlob  = "go vet has no glob: the analyzer takes every package"
)

// entryOptions is what an entry's options may hold.
type entryOptions struct {
	Build string                     `json:"build"`
	Flags map[string]json.RawMessage `json:"flags"`
}

// building is one build as it is read.
type building struct {
	req wire.BuildRequest
	// all is what every entry says, held to be one; on and flags are of the entries that are on.
	all   analyzers
	build string
	on    map[string]bool
	flags map[string]string
	out   []wire.NotDone
}

func (b *building) miss(rule, what, why string, folders ...string) {
	n := wire.NotDone{Rule: rule, What: what, Folders: append([]string{}, folders...), Why: why}
	if !slices.ContainsFunc(b.out, func(o wire.NotDone) bool {
		return o.Rule == n.Rule && o.What == n.What && o.Why == n.Why && slices.Equal(o.Folders, n.Folders)
	}) {
		b.out = append(b.out, n)
	}
}

// Build writes go-analyzers.json, one for the repository: the build the entries' options name, which is one for all of
// them, the analyzers that are on, one for each entry's key, and their flags. go vet has one run with no level and no
// glob, so what asks for either is not done, and is said. shown.json, which no run reads, holds what is at report and
// what the project's changes show. With no analyzer on there is no go-analyzers.json, whose list may not be empty, and
// shown.json is the one file: a build answers at least one.
func (GoVet) Build(req wire.BuildRequest) (wire.BuildResponse, error) {
	// gragas sends the file build.own names. To build without it would drop the project's lines and say nothing.
	if len(req.Own) > 0 {
		return wire.BuildResponse{}, plugin.Refusedf("/own/0", "the plugin takes no lines of a project's own yet: delete project.json")
	}
	b := &building{req: req, all: analyzers{Flags: map[string]string{}}, on: map[string]bool{}, flags: map[string]string{}, out: []wire.NotDone{}}
	for i, pkg := range req.Packages {
		for j, e := range pkg.Entries {
			if err := b.take(pkg.Folder, e); err != nil {
				return wire.BuildResponse{}, plugin.Refusedf(fmt.Sprintf("/packages/%d/entries/%d", i, j), "the entry of %q: %s", e.Key, err)
			}
		}
	}
	if err := b.readsBack(); err != nil {
		return wire.BuildResponse{}, err
	}
	b.undone()
	out := wire.BuildResponse{Files: []wire.BuiltFile{}, Requires: []wire.Requirement{}, Lines: []wire.AddLine{}, NotDone: b.out}
	add := func(name string, role wire.Role, v any) error {
		text, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return plugin.Bugf("%s does not write: %v", name, err)
		}
		out.Files = append(out.Files, wire.BuiltFile{Path: name, Text: string(text) + "\n", Role: role})
		return nil
	}
	if len(b.on) > 0 {
		if err := add(placed, wire.RoleBuilt, analyzers{Build: b.build, On: slices.Sorted(maps.Keys(b.on)), Flags: b.flags}); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	report := []wire.RuleLevel{}
	for _, l := range req.Level {
		if l.Level == wire.SetReport {
			report = append(report, l)
		}
	}
	if len(b.on) == 0 || len(report)+len(req.Shown) > 0 {
		if err := add(shownName, wire.RoleShown, struct {
			Report []wire.RuleLevel  `json:"report"`
			Shown  []wire.RuleChange `json:"shown"`
		}{report, append([]wire.RuleChange{}, req.Shown...)}); err != nil {
			return wire.BuildResponse{}, err
		}
	}
	return out, nil
}

// leftOut and level are whether the project leaves rule out of folder, or gives it that level there.
func (b *building) leftOut(rule, folder string) bool {
	return slices.ContainsFunc(b.req.LeftOut, func(d wire.RuleLeftOut) bool { return d.Rule == rule && within(d.Folders, folder) })
}

func (b *building) level(rule, folder string, level wire.RuleSetting) bool {
	return slices.ContainsFunc(b.req.Level, func(l wire.RuleLevel) bool {
		return l.Rule == rule && l.Level == level && within(l.Folders, folder)
	})
}

// live is whether an entry is on in folder: it has a rule that is neither left out nor at report there, or no rule.
func (b *building) live(folder string, e wire.BuildEntry) bool {
	return !e.Off && (len(e.Rules) == 0 || slices.ContainsFunc(e.Rules, func(rule string) bool {
		return !b.leftOut(rule, folder) && !b.level(rule, folder, wire.SetReport)
	}))
}

// take adds one entry: its key to what is on, and its options to the file.
func (b *building) take(folder string, e wire.BuildEntry) error {
	if e.Target != "source" {
		return fmt.Errorf("this plugin serves the source target, not %s", e.Target)
	}
	if v := strings.TrimSpace(string(e.Value)); v != "" && v != "null" {
		return errors.New("it has a value, which no analyzer takes: a flag is set by its options")
	}
	if err := analyzerName(e.Key); err != nil {
		return err
	}
	o, err := options(e.Options)
	if err != nil {
		return err
	}
	if o.Build != "" {
		if module.CheckImportPath(o.Build) != nil {
			return fmt.Errorf("build %q is not an import path", o.Build)
		}
		if b.all.Build != "" && b.all.Build != o.Build {
			return fmt.Errorf("build %q, and another entry names %q: one build runs", o.Build, b.all.Build)
		}
		b.all.Build = o.Build
	}
	live := b.live(folder, e)
	if live {
		b.on[e.Key] = true
		if o.Build != "" {
			b.build = o.Build
		}
	}
	for _, name := range slices.Sorted(maps.Keys(o.Flags)) {
		if !word.MatchString(name) {
			return fmt.Errorf("%q is no flag's name", name)
		}
		value, err := flagValue(o.Flags[name])
		// An analyzer takes an empty flag as nothing to check, and go vet then ends clean.
		if err == nil && value == "" {
			err = errors.New("an empty value: a flag that is not wanted is left out")
		}
		if err != nil {
			return fmt.Errorf("the flag %s: %w", name, err)
		}
		full := e.Key + "." + name
		if was, twice := b.all.Flags[full]; twice && was != value {
			return fmt.Errorf("the flag %s is %q, and another entry says %q", name, value, was)
		}
		b.all.Flags[full] = value
		if live {
			b.flags[full] = value
		}
	}
	return nil
}

// readsBack refuses an entry that is on and whose options Entries would not give back as they are written: the file
// holds one build for every analyzer and one set of flags for each, so a check of the file would hold the entry to
// options its rule did not ask for, or not judge the rule at all.
func (b *building) readsBack() error {
	for i, pkg := range b.req.Packages {
		for j, e := range pkg.Entries {
			if !b.live(pkg.Folder, e) {
				continue
			}
			at := fmt.Sprintf("/packages/%d/entries/%d", i, j)
			read, err := readBack(e.Key, b.build, b.flags)
			if err != nil {
				return plugin.Bugf("the options of %s: %s", e.Key, err)
			}
			same, err := sameOptions(e.Options, read)
			if err != nil {
				return plugin.Bugf("the options of %s: %s", e.Key, err)
			}
			if same {
				continue
			}
			want := "no options"
			if read != nil {
				want = "the options " + string(read)
			}
			return plugin.Refusedf(at, "the entry of %q: its options would not read back as written: one build runs, with one set of flags for each analyzer, so write %s in every entry of this key that is on", e.Key, want)
		}
	}
	return nil
}

// sameOptions is whether asked and read are the same JSON, in whatever order their keys stand. Nothing and null are one.
func sameOptions(asked wire.Value, read []byte) (bool, error) {
	canonical := func(raw []byte) (string, error) {
		var v any
		if len(bytes.TrimSpace(raw)) > 0 {
			if err := json.Unmarshal(raw, &v); err != nil {
				return "", err
			}
		}
		out, err := json.Marshal(v)
		return string(out), err
	}
	a, err := canonical([]byte(asked))
	if err != nil {
		return false, err
	}
	r, err := canonical(read)
	return a == r, err
}

// undone lists what of the entries and the decisions go vet cannot do, once every analyzer that is on is known.
func (b *building) undone() {
	for _, pkg := range b.req.Packages {
		for _, e := range pkg.Entries {
			for _, rule := range e.Rules {
				b.rule(pkg.Folder, e, rule)
			}
		}
	}
	for _, c := range b.req.Changed {
		b.miss(c.Rule, "change", "an analyzer has no value to change", c.Folders...)
	}
}

// rule is what of one rule of one entry is not done.
func (b *building) rule(folder string, e wire.BuildEntry, rule string) {
	on := b.on[e.Key]
	switch {
	case e.Off:
		return
	case b.leftOut(rule, folder):
		if on {
			b.miss(rule, "leave-out", staysOn, at(folder)...)
		}
		return
	case b.level(rule, folder, wire.SetReport):
		why := noQuiet
		if on {
			why = staysOn
		}
		b.miss(rule, "level", why, at(folder)...)
		return
	}
	if e.Trial || e.Severity == wire.SeverityWarning || b.level(rule, folder, wire.SetWarn) {
		b.miss(rule, "level-warn", noLevel, at(folder)...)
	}
	if len(e.Files) > 0 {
		b.miss(rule, "files", noGlob, at(folder)...)
	}
	if len(e.Exempt) > 0 {
		b.miss(rule, "exempt", noGlob, at(folder)...)
	}
	for _, d := range b.req.LeftOut {
		if under := below(d.Folders, folder); d.Rule == rule && len(under) > 0 {
			b.miss(rule, "leave-out-folder", staysOn, under...)
		}
	}
	for _, l := range b.req.Level {
		under := below(l.Folders, folder)
		switch {
		case l.Rule != rule || len(under) == 0:
		case l.Level == wire.SetWarn:
			b.miss(rule, "level-warn", noLevel, under...)
		case l.Level == wire.SetReport:
			b.miss(rule, "level", staysOn, under...)
		}
	}
}

// options reads an entry's options, with no key this plugin does not take.
func options(v wire.Value) (entryOptions, error) {
	var o entryOptions
	raw := strings.TrimSpace(string(v))
	if raw == "" || raw == "null" {
		return o, nil
	}
	dec := json.NewDecoder(strings.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&o); errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return o, errors.New("its options end early")
	} else if err != nil {
		return o, fmt.Errorf("its options hold build and flags: %w", err)
	}
	return o, ended(dec)
}

// flagValue is a flag's list of words joined by commas, as the command line takes it. A flag is always a list: gragas
// fills one from a project's place as a list, also for one value. The refusal says what to write instead.
func flagValue(raw json.RawMessage) (string, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	switch x := v.(type) {
	case []any:
		words := []string{}
		for _, item := range x {
			switch s, ok := item.(string); {
			case !ok:
				return "", fmt.Errorf("a list holds words, and %v is not text", item)
			case s == "":
				return "", errors.New("an empty value: a list holds no empty word")
			case strings.Contains(s, ","):
				return "", fmt.Errorf("a list holds words with no comma, and %q holds one", s)
			default:
				words = append(words, s)
			}
		}
		return strings.Join(words, ","), nil
	case string:
		if x == "" {
			return "", nil
		}
		return "", asList(strings.Split(x, ","))
	case bool, float64:
		return "", asList([]string{strings.TrimSpace(string(raw))})
	}
	return "", errors.New("a value is a list of words")
}

// asList refuses a value that is not a list, with the list to write.
func asList(words []string) error {
	list, err := json.Marshal(words)
	if err != nil {
		return err
	}
	return fmt.Errorf("a value is a list of words: write %s", list)
}
