package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// Compare holds what Stylelint printed of the project's config, which is what the plugin's own plan for that config
// gave, against each package's entries. A print holds what is in effect and no line of a file, so an answer names the
// config file with line 0. A known difference is a line. What cannot be told is said with the reason, never left out.
func (s Stylelint) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out, unseen, err := s.compared(req)
	bareValues(out.Lines)
	out.Unseen = unseen
	return out, err
}

// compared is Compare with what was read and cannot be seen whole apart: it ends no check, and no rule reads covered
// beside it.
func (s Stylelint) compared(req wire.CompareRequest) (out wire.CompareResponse, unseen []wire.Unread, err error) {
	out = wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	if len(req.Own) == 0 {
		return out, nil, nil
	}
	own := req.Own[0]
	unread := func(file, why string) {
		out.Unread = append(out.Unread, wire.Unread{File: file, Why: why})
	}
	notSeen := func(why string) {
		unseen = append(unseen, wire.Unread{File: own.Path, Why: why})
	}
	// the plan prints the first config alone
	for _, other := range req.Own[1:] {
		unread(other.Path, "Stylelint reads one config, and "+own.Path+" was compared")
	}
	if _, run := plugin.LastRun(req.Results); run == nil {
		unread(own.Path, "no print of this config was handed over")
		return out, nil, nil
	}
	data := own.Data
	read := data
	root, written, without, isWritten := writtenLayers(own.Path, data.Text())
	if isWritten {
		read = wire.Bytes{Data: []byte(without)}
	}
	got, err := s.Entries(wire.EntriesRequest{Gathered: wire.Gathered{
		ToolVersion: req.ToolVersion,
		Config:      []wire.Config{{Path: own.Path, Data: &read}},
		Have:        req.Results,
	}, Target: "source"})
	if err != nil {
		unread(own.Path, err.Error())
		return out, nil, nil
	}
	_, overrides, err := builtLayers(own.Path, data.Text())
	if err != nil {
		unread(own.Path, err.Error())
		return out, nil, nil
	}
	// printed is what the print of one probe holds; silent are the rules an override sets where the file itself says
	// nothing of them and takes from another, so what holds outside the override is not known.
	var doc printed
	if _, run := plugin.LastRun(req.Results); run.Stdout != nil {
		// Entries read the same bytes above.
		_ = json.Unmarshal(run.Stdout.Raw(), &doc)
	}
	silent := map[string]bool{}
	if isWritten {
		overrides = written
		stated, err := readEntries(root.Rules, root.Directives, doc.DefaultSeverity)
		if err != nil {
			unread(own.Path, err.Error())
			return out, nil, nil
		}
		if extends(data.Text()) {
			for _, o := range written {
				for rule := range o.Rules {
					if _, says := root.Rules[rule]; !says {
						silent[rule] = true
					}
				}
			}
			says := map[string]bool{}
			for _, e := range stated {
				rule, _, _ := strings.Cut(e.Key, ":")
				says[rule] = true
			}
			got.Entries = append(slices.DeleteFunc(got.Entries, func(e wire.Entry) bool {
				rule, _, _ := strings.Cut(e.Key, ":")
				return says[rule] || silent[rule]
			}), stated...)
		} else {
			got.Entries = stated
		}
		if got.Entries, err = excepted(got.Entries, written, doc.DefaultSeverity); err != nil {
			unread(own.Path, err.Error())
			return out, nil, nil
		}
	}
	lines := overrideLines(own.Path, data.Text())
	if leavesOut(req.Results) {
		notSeen("the config sets ignoreFiles, and whether the files it names are checked is not compared")
	}
	if goesBeyond(own.Path, data.Text()) {
		notSeen("the config takes from a package or a file beside it, whose overrides are not compared")
	}
	have := map[string]wire.Entry{}
	for _, e := range got.Entries {
		have[e.Key] = e
	}
	for _, pkg := range req.Packages {
		folders := []string{pkg.Folder}
		asked := map[string]bool{}
		// matched is the properties of a shared rule, written whole by the project, that stand for our parts.
		matched := map[string]map[string]bool{}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			if rule, _ := sets(ours.Key); silent[rule] || silent[ours.Key] {
				notSeen(pkg.Folder + ": only an override sets " + cmp.Or(rule, ours.Key) + " in this file, and what holds elsewhere is not read")
				continue
			}
			theirs, found := have[ours.Key], have[ours.Key].On
			held := ours.Key
			if rule, isPart := sets(ours.Key); isPart && !found {
				held = rule
				var properties []string
				if theirs, properties = within(have[rule], ours.Value); len(properties) > 0 {
					found = true
					if matched[rule] == nil {
						matched[rule] = map[string]bool{}
					}
					for _, p := range properties {
						matched[rule][p] = true
					}
				}
			}
			if found && notRead(have[held]) {
				notSeen(pkg.Folder + ": an override sets " + held + " for some files in a way that is not read")
			}
			if !found {
				if len(ours.Files) > 0 || len(ours.Exempt) > 0 {
					_, stated := have[held]
					probe := path.Join(path.Dir(own.Path), probeName)
					inProbe := (pkg.Folder == "" || strings.HasPrefix(probe, pkg.Folder+"/")) && inScope(ours.Files, ours.Exempt, probe)
					switch {
					// The built file's override for a scope the probe is not in is in no print, so a config that takes it may hold it.
					case !stated && !overrideSets(overrides, held) && !goesBeyond(own.Path, data.Text()) &&
						(inProbe || !namesBuilt(own.Path, data.Text())):
					case inProbe && !probeHolds(doc, ours.PresetEntry, held):
						looser := true
						for _, rule := range ours.Rules {
							out.Lines = append(out.Lines, wire.CompareLine{File: own.Path, Rule: rule, Folders: folders, Verdict: wire.VerdictWeaker, Looser: &looser,
								Ours: shown(ours.Severity, ours.Value, ours.Options), Theirs: theirsOf(have[held])})
						}
						continue
					default:
						notSeen(pkg.Folder + ": no file of the scope of " + ours.Key + " was looked at, so whether it holds there is not known")
						continue
					}
				}
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders})
				}
				continue
			}
			side, known := stands(ours.PresetEntry, theirs)
			line := wire.CompareLine{File: own.Path, Folders: folders, Verdict: wire.VerdictCovered,
				Ours: shown(ours.Severity, ours.Value, ours.Options), Theirs: shown(theirs.Severity, theirs.Value, theirs.Options)}
			// Each override that holds another setting is a line of its own: a difference, looser where it has the rule
			// off or lower.
			differs := false
			for i, o := range overrides {
				root := have[held]
				root.Key = held
				set, err := excepted([]wire.Entry{root}, everyRead([]layer{o}), doc.DefaultSeverity)
				if err != nil {
					unread(own.Path, err.Error())
					return out, nil, nil
				}
				at := slices.IndexFunc(set, func(e wire.Entry) bool { return e.Key == held })
				if at < 0 || !setOtherwise(set[at]) {
					continue
				}
				// an override that holds ours is no line, whatever the project's root holds
				x := set[at].Except[0]
				its := wire.Entry{Key: held, On: *x.On, Severity: x.Severity, Value: x.Value, Options: x.Options}
				if held != ours.Key {
					part, properties := within(its, ours.Value)
					if len(properties) == 0 {
						part.On = false
					}
					its = part
				}
				side, known := 0, false
				if its.On {
					side, known = stands(ours.PresetEntry, its)
				}
				if known && side == 0 {
					continue
				}
				differs = true
				there := line
				whole := wire.Entry{On: *x.On, Severity: x.Severity, Value: x.Value, Options: x.Options}
				there.Verdict, there.Theirs, there.Folders = wire.VerdictWeaker, theirsFor(whole, o.Files), plainly(o.Files, path.Dir(own.Path), pkg.Folder)
				// The line's folders say all of patterns that name whole folders. A part of a rule's list keeps them, as
				// the override's value is the whole list.
				byFolders := false
				if held == ours.Key && whole.On && !slices.ContainsFunc(o.Files, func(f string) bool { return !wholeFolder.MatchString(f) }) {
					there.Theirs, byFolders = theirsOf(whole), true
				}
				if !its.On || side != 0 {
					looser := !its.On || side < 0
					there.Looser = &looser
					if !looser {
						there.Verdict = wire.VerdictStricter
					}
				}
				// gragas records a line with a number by its text and theirs, and neither would change with the folders.
				if i < len(lines) && !byFolders {
					there.Line = lines[i]
				}
				for _, rule := range ours.Rules {
					there.Rule = rule
					out.Lines = append(out.Lines, there)
				}
			}
			switch {
			case !known:
				line.Verdict = wire.VerdictWeaker
			case side != 0:
				looser := side < 0
				line.Looser, line.Verdict = &looser, wire.VerdictStricter
				if looser {
					line.Verdict = wire.VerdictWeaker
				}
			case differs:
				continue
			}
			for _, rule := range ours.Rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
		for _, key := range slices.Sorted(maps.Keys(have)) {
			theirs := have[key]
			if !theirs.On || asked[key] {
				continue
			}
			if held := matched[key]; len(held) > 0 {
				var rest map[string]json.RawMessage
				if json.Unmarshal(theirs.Value, &rest) != nil {
					continue
				}
				maps.DeleteFunc(rest, func(p string, _ json.RawMessage) bool { return held[p] })
				if len(rest) == 0 {
					continue
				}
				theirs.Value, _ = json.Marshal(rest)
			}
			out.Lines = append(out.Lines, wire.CompareLine{File: own.Path, Folders: folders, Verdict: wire.VerdictExtra,
				Theirs: shown(theirs.Severity, theirs.Value, theirs.Options)})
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

// leavesOut reports whether the printed config names files that Stylelint does not read.
func leavesOut(have []wire.Result) bool {
	var printed map[string]json.RawMessage
	_, run := plugin.LastRun(have)
	return run != nil && run.Stdout != nil && json.Unmarshal(run.Stdout.Raw(), &printed) == nil && printed["ignoreFiles"] != nil
}

// notRead reports whether some files set the entry in a way that is not read.
func notRead(e wire.Entry) bool {
	return slices.ContainsFunc(e.Except, func(x wire.Except) bool { return x.Partial || x.On == nil })
}

// setOtherwise reports whether some files have the entry off or set otherwise than the rest.
func setOtherwise(e wire.Entry) bool {
	return slices.ContainsFunc(e.Except, func(x wire.Except) bool {
		return x.On != nil && (!*x.On || x.Severity != e.Severity || !bytes.Equal(x.Value, e.Value) || !bytes.Equal(x.Options, e.Options))
	})
}

// probeHolds says whether the print of the probe has ours on and no lower than we do.
func probeHolds(doc printed, ours wire.PresetEntry, held string) bool {
	entries, err := readEntries(doc.Rules, doc.Directives, doc.DefaultSeverity)
	at := slices.IndexFunc(entries, func(e wire.Entry) bool { return e.Key == held })
	if err != nil || at < 0 {
		return false
	}
	its := entries[at]
	if held != ours.Key {
		part, properties := within(its, ours.Value)
		if len(properties) == 0 {
			return false
		}
		its = part
	}
	side, known := stands(ours, its)
	return its.On && known && side >= 0
}

// within is the shared rule as far as it speaks of the properties of our part, and those properties: none where the
// rule is off or holds none of them.
func within(whole wire.Entry, part wire.Value) (wire.Entry, []string) {
	var ours, theirs map[string]json.RawMessage
	if !whole.On || json.Unmarshal(part, &ours) != nil || json.Unmarshal(whole.Value, &theirs) != nil {
		return wire.Entry{}, nil
	}
	held := map[string]json.RawMessage{}
	for p := range ours {
		if v, ok := theirs[p]; ok {
			held[p] = v
		}
	}
	if len(held) == 0 {
		return wire.Entry{}, nil
	}
	whole.Value, _ = json.Marshal(held)
	return whole, slices.Collect(maps.Keys(held))
}

// stands is where the project's entry stands against ours: below 0 it is looser in some way, above 0 stricter in some
// way and looser in none, 0 the same. False is a difference with no direction.
func stands(ours wire.PresetEntry, theirs wire.Entry) (int, bool) {
	sides, unknown := []int{}, false
	warns := ours.Trial || ours.Severity == wire.SeverityWarning
	switch {
	case warns && theirs.Severity != wire.SeverityWarning:
		sides = append(sides, 1)
	case !warns && theirs.Severity == wire.SeverityWarning:
		sides = append(sides, -1)
	}
	rule, _, _ := strings.Cut(ours.Key, ":")
	value := ours.Value
	if len(value) == 0 {
		value = wire.Value("true")
	}
	var a, b any
	if json.Unmarshal(value, &a) != nil || json.Unmarshal(theirs.Value, &b) != nil {
		unknown = true
	} else if side, known := valueSide(rule, a, b); known {
		sides = append(sides, side)
	} else {
		unknown = true
	}
	// An option may loosen or tighten a rule. Which is known of a list named ignore… alone.
	x, y := judging(ours.Options), judging(theirs.Options)
	both := map[string]any{} // options written as null leave x or y nil
	maps.Copy(both, x)
	maps.Copy(both, y)
	for _, name := range slices.Sorted(maps.Keys(both)) {
		if reflect.DeepEqual(x[name], y[name]) {
			continue
		}
		if side, known := ignoreSide(name, x, y); known {
			sides = append(sides, side)
		} else {
			unknown = true
		}
	}
	switch {
	case len(sides) > 0 && slices.Min(sides) < 0:
		return -1, true
	case unknown:
		return 0, false
	case len(sides) == 0:
		return 0, true
	}
	return slices.Max(sides), true
}

// judging is the options that say what a rule reports: not its message, its link or whether it fixes.
func judging(options wire.Value) map[string]any {
	out := map[string]any{}
	if len(options) > 0 && json.Unmarshal(options, &out) != nil {
		return map[string]any{"": string(options)}
	}
	for _, name := range []string{"message", "url", "disableFix"} {
		delete(out, name)
	}
	return out
}

// valueSide is the same of one rule's primary option. A direction is known of a limit, where a lower number is
// stricter, and of a list of what is allowed or disallowed.
func valueSide(rule string, ours, theirs any) (int, bool) {
	if reflect.DeepEqual(ours, theirs) {
		return 0, true
	}
	switch {
	case strings.HasSuffix(rule, "-disallowed-list"):
		return listSide(ours, theirs, 1)
	case strings.HasSuffix(rule, "-allowed-list"):
		return listSide(ours, theirs, -1)
	}
	a, aok := ours.(float64)
	b, bok := theirs.(float64)
	if !aok || !bok || !strings.HasPrefix(rule, "max-") && !strings.Contains(rule, "-max-") {
		return 0, false
	}
	if b > a {
		return -1, true
	}
	return 1, true
}

// listSide compares two lists, or two objects of a list by property. more is the side of a list that holds more: 1 where
// each item is banned, -1 where each is allowed. A property that only one of them names is restricted only there.
func listSide(ours, theirs any, more int) (int, bool) {
	a, aok := ours.(map[string]any)
	b, bok := theirs.(map[string]any)
	if aok != bok {
		return 0, false
	}
	sides, unknown := []int{}, false
	if aok {
		for p := range a {
			if _, ok := b[p]; !ok {
				sides = append(sides, -1)
				continue
			}
			side, known := itemSide(a[p], b[p], more)
			unknown = unknown || !known
			if known {
				sides = append(sides, side)
			}
		}
		for p := range b {
			if _, ok := a[p]; !ok {
				sides = append(sides, 1)
			}
		}
	} else {
		return itemSide(ours, theirs, more)
	}
	switch {
	case len(sides) > 0 && slices.Min(sides) < 0:
		return -1, true
	case unknown:
		return 0, false
	case len(sides) == 0:
		return 0, true
	}
	return slices.Max(sides), true
}

// itemSide compares the items of two lists. A /regex/ among those only one holds may cover others, so it says nothing.
func itemSide(ours, theirs any, more int) (int, bool) {
	list := func(v any) []any {
		if l, ok := v.([]any); ok {
			return l
		}
		return []any{v}
	}
	ourOnly, p := onlyIn(list(ours), list(theirs))
	theirOnly, q := onlyIn(list(theirs), list(ours))
	switch {
	case p || q:
		return 0, false
	case ourOnly > 0 && theirOnly > 0:
		return -1, true
	case theirOnly > 0:
		return more, true
	case ourOnly > 0:
		return -more, true
	}
	return 0, true
}

// onlyIn counts the items of a that b does not hold. pattern is whether one of them may cover others.
func onlyIn(a, b []any) (n int, pattern bool) {
	for _, item := range a {
		if !slices.ContainsFunc(b, func(o any) bool { return reflect.DeepEqual(item, o) }) {
			s, text := item.(string)
			pattern = pattern || !text || strings.HasPrefix(s, "/")
			n++
		}
	}
	return n, pattern
}

// ignoreSide is the side of an option that is a list of what a rule passes over, compared by set: one that ignores
// less of the same names is stricter. Other names, or a /regex/ among those only one holds, give no direction.
func ignoreSide(name string, ours, theirs map[string]any) (int, bool) {
	list := func(options map[string]any) ([]any, bool) {
		v, there := options[name]
		l, ok := v.([]any)
		return l, ok || !there
	}
	a, aok := list(ours)
	b, bok := list(theirs)
	if !strings.HasPrefix(name, "ignore") || !aok || !bok {
		return 0, false
	}
	ourOnly, p := onlyIn(a, b)
	theirOnly, q := onlyIn(b, a)
	switch {
	case p || q || ourOnly > 0 && theirOnly > 0:
		return 0, false
	case theirOnly > 0:
		return -1, true
	case ourOnly > 0:
		return 1, true
	}
	return 0, true
}

// theirsOf is the project's whole value, "off" where it has the rule off.
func theirsOf(e wire.Entry) wire.Value {
	if !e.On {
		e.Severity = "off"
	}
	return shown(e.Severity, e.Value, e.Options)
}

// theirsFor is theirsOf for an override's line, with the override's files: neither the line's own text nor its folders
// say which they are, and a recorded line must not hold for more of them.
func theirsFor(e wire.Entry, files []string) wire.Value {
	out := map[string]any{}
	// theirsOf writes an object, and every member here is JSON already
	_ = json.Unmarshal(theirsOf(e), &out)
	out["files"] = files
	data, _ := json.Marshal(out)
	return data
}

func shown(severity wire.Severity, value, options wire.Value) wire.Value {
	out := map[string]any{}
	if severity != "" {
		out["severity"] = severity
	}
	if len(value) > 0 {
		out["value"] = json.RawMessage(value)
	}
	if len(options) > 0 {
		out["options"] = json.RawMessage(options)
	}
	// every member is JSON already
	data, _ := json.Marshal(out)
	return data
}

// plainPattern is a pattern that names a folder plainly, as old/** does.
var plainPattern = regexp.MustCompile(`^(?:\./)?([^*?{}\[\]!()]+)/\*\*(?:/\*(?:\.\w+)?)?$`)

// wholeFolder is a pattern that names every file of a folder.
var wholeFolder = regexp.MustCompile(`^(?:\./)?[^*?{}\[\]!()]+/\*\*(?:/\*)?$`)

// plainly is the folders, from the project's root, of an override whose every pattern names one plainly, else the
// package's. Stylelint reads a pattern from the folder of the config, base.
func plainly(files []string, base, folder string) []string {
	var out []string
	for _, f := range files {
		m := plainPattern.FindStringSubmatch(f)
		if m == nil {
			return []string{folder}
		}
		at := path.Join(base, m[1])
		if at == "." {
			at = ""
		}
		out = append(out, at)
	}
	return out
}

// overrideLines is the line each override of a JSON or YAML config starts on.
func overrideLines(name, text string) []int {
	var doc struct {
		Overrides []yaml.Node `yaml:"overrides"`
	}
	if javascript(name) || yaml.Unmarshal([]byte(text), &doc) != nil {
		return nil
	}
	var out []int
	for _, o := range doc.Overrides {
		out = append(out, o.Line)
	}
	return out
}

// overrideSets says whether an override names the rule.
func overrideSets(overrides []layer, key string) bool {
	rule, _, _ := strings.Cut(key, ":")
	return slices.ContainsFunc(overrides, func(o layer) bool { _, ok := o.Rules[rule]; return ok })
}
