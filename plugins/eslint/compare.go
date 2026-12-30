package main

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the config ESLint prints for each package's folder against the rule book's entries for it. A
// project's config is a program, so what is compared is what is in effect and no line of a file is named: a line is 0.
// What a project sets twice does not show there, so no line is twice.

const (
	verdictCovered  = "covered"
	verdictStricter = "stricter"
	verdictWeaker   = "weaker"
	verdictExtra    = "extra"
)

type (
	packageEntry   = wire.BuildEntry
	packageEntries = wire.BuildPackage
)

type compareRequest struct {
	ToolVersion string
	Config      []wire.Config
	Packages    []packageEntries
	Own         []wire.File
	// Printed is, by folder, the prints of the config in effect there: one, or one for a JavaScript file and one for a
	// TypeScript file. It holds each package's folder and each folder below one that the config names.
	Printed map[string][]wire.Result
	// Placed is the same of our own placed file alone, which holds the rule book's entries and nothing of the
	// project's: ESLint fills in a rule's defaults there as it does in the project's.
	Placed map[string][]wire.Result
	// Half is the folders of Printed where one probe has no print.
	Half []string
}

type comparedLine struct {
	File    string   `json:"file"`
	Line    int      `json:"line"`
	EndLine int      `json:"end_line"`
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
	Verdict string   `json:"verdict"`
	Ours    any      `json:"ours,omitempty"`
	Theirs  any      `json:"theirs,omitempty"`
	Looser  *bool    `json:"looser,omitempty"`
}

type missingRule struct {
	Rule    string   `json:"rule"`
	Folders []string `json:"folders"`
}

type unreadFile struct {
	File string `json:"file"`
	Why  string `json:"why"`
}

type compareResponse struct {
	Lines   []comparedLine `json:"lines"`
	Missing []missingRule  `json:"missing"`
	Unread  []unreadFile   `json:"unread"`
	// Unseen is what was read and cannot be seen whole. It ends no check, and no rule reads covered beside it.
	Unseen []unreadFile `json:"unseen,omitempty"`
}

// inEffect is what a folder's prints hold of each key: the entry of the two read as one first, which says whether it
// runs, and then each print's own where it is on, since a JavaScript and a TypeScript file can hold two values. A ban
// of entries is as heldInScope leaves it.
func (e Eslint) inEffect(r compareRequest, prints []wire.Result, folder string, entries []packageEntry) (map[string][]wire.Entry, error) {
	req := wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: r.ToolVersion, Config: r.Config, Have: prints[:1]}, Target: "source"}
	out, err := e.printed(req)
	if err != nil {
		return nil, err
	}
	read := []wire.EntriesResponse{out}
	if len(prints) > 1 {
		req.Have = prints[:2]
		ts, err := e.printed(req)
		if err != nil {
			return nil, err
		}
		both, err := merged(out, ts)
		if err != nil {
			return nil, err
		}
		read = []wire.EntriesResponse{both, out, ts}
	}
	byKey := map[string][]wire.Entry{}
	for i, one := range read {
		for _, entry := range one.Entries {
			if i == 0 || entry.On {
				byKey[entry.Key] = append(byKey[entry.Key], entry)
			}
		}
	}
	perPrint := read
	if len(read) > 1 {
		perPrint = read[1:]
	}
	for _, ours := range entries {
		heldInScope(byKey, perPrint, prints, folder, ours)
	}
	return byKey, nil
}

// heldInScope holds a ban to the probed files of its own scope: it is held where each of them holds it, since another
// list of its rule takes it from a file, and a print of a file outside that scope neither takes it away nor brings it
// back. A print that holds it without our mark holds it under the plain rule, at that print's own level.
func heldInScope(byKey map[string][]wire.Entry, perPrint []wire.EntriesResponse, prints []wire.Result, folder string, ours packageEntry) {
	rule, _, ban := splitBan(ours.Key)
	if !ban || len(byKey[ours.Key]) == 0 {
		return
	}
	// like is our ban as the print that marks it states it, which an unmarked one is compared as.
	like := ours.PresetEntry
	like.Value, like.Options = byKey[ours.Key][0].Value, byKey[ours.Key][0].Options
	var in []wire.Entry
	unmarked := false
	for i, one := range perPrint {
		if !inScope(ours.Files, ours.Exempt, path.Join(folder, probes[i])) {
			continue
		}
		on := func(key string) func(wire.Entry) bool {
			return func(e wire.Entry) bool { return e.Key == key && e.On }
		}
		if at := slices.IndexFunc(one.Entries, on(ours.Key)); at >= 0 {
			in = append(in, one.Entries[at])
			continue
		}
		var held []wire.Entry
		if at := slices.IndexFunc(one.Entries, on(rule)); at >= 0 {
			held, _ = beside(like, rule, []wire.Entry{one.Entries[at]}, prints[i:i+1])
		}
		if len(held) == 0 {
			delete(byKey, ours.Key)
			return
		}
		in, unmarked = append(in, held[0]), true
	}
	// Where a print lies outside the scope, or holds it without the mark, what the two read as one is not this ban's.
	if len(in) > 0 && (unmarked || len(in) < len(perPrint)) {
		byKey[ours.Key] = in
	}
}

// kinds is the entries of the JavaScript print and of the TypeScript print, each by its key, and nil where there is
// one print alone or a print does not read, which inEffect says.
func (e Eslint) kinds(r compareRequest, prints []wire.Result) []map[string]wire.Entry {
	if len(prints) < 2 {
		return nil
	}
	req := wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: r.ToolVersion, Config: r.Config}, Target: "source"}
	var out []map[string]wire.Entry
	for n := range 2 {
		req.Have = prints[:n+1]
		one, err := e.printed(req)
		if err != nil {
			return nil
		}
		byKey := map[string]wire.Entry{}
		for _, entry := range one.Entries {
			byKey[entry.Key] = entry
		}
		out = append(out, byKey)
	}
	return out
}

// byKind is theirs, and where the two kinds' prints hold a rule of ours differently, what each holds: the one value
// would stay the same while the other print's is loosened. A rule read from the TypeScript print alone has one. A ban
// that a print holds without our mark stands there under its plain rule's key, as beside reads it from that print.
func byKind(want wire.PresetEntry, kinds []map[string]wire.Entry, prints []wire.Result, theirs map[string]any) map[string]any {
	if kinds == nil {
		return theirs
	}
	rule, _, ban := splitBan(want.Key)
	name := want.Key
	if ban {
		name = rule
	}
	if typed, err := readsTyped(name); err != nil || typed || typeScriptAlone(name) {
		return theirs
	}
	var shown []map[string]any
	var as []string
	for i, byKey := range kinds {
		one := shownEntry("off", nil, nil)
		entry, ok := byKey[want.Key]
		if plain, has := byKey[rule]; !ok && ban && has {
			held, _ := beside(want, rule, []wire.Entry{plain}, prints[i:i+1])
			if ok = len(held) > 0; ok {
				entry = held[0]
			}
		}
		if ok && entry.On {
			entry = read(want, entry)
			one = shownEntry(entry.Severity, entry.Value, entry.Options)
		}
		shown, as = append(shown, one), append(as, jsonOf(one))
	}
	if as[0] == as[1] {
		return theirs
	}
	return map[string]any{"javascript": shown[0], "typescript": shown[1]}
}

// jsonOf is theirs as it is recorded. Every member of it is JSON already.
func jsonOf(theirs map[string]any) string {
	data, _ := json.Marshal(theirs)
	return string(data)
}

// read is an entry with a rule's one option as its value, which is how the rule book writes it.
func read(ours wire.PresetEntry, theirs wire.Entry) wire.Entry {
	if len(ours.Value) > 0 && len(theirs.Value) == 0 && isScalar(theirs.Options) {
		theirs.Value, theirs.Options = theirs.Options, nil
	}
	return theirs
}

// holds is whether a print states everything the rule book's entry does, whatever it has beside it.
func holds(stated, printed any) bool {
	a, ok := stated.(map[string]any)
	if !ok {
		return reflect.DeepEqual(stated, printed)
	}
	b, ok := printed.(map[string]any)
	if !ok {
		return false
	}
	for member := range a {
		if !holds(a[member], b[member]) {
			return false
		}
	}
	return true
}

// filled is the rule book's entry as ESLint prints our own file, defaults and all, and false where our file does not
// give the linter what the entry says.
func filled(ours wire.PresetEntry, printed wire.Entry) (wire.PresetEntry, bool) {
	printed = read(ours, printed)
	for _, pair := range [][2]wire.Value{{ours.Value, printed.Value}, {ours.Options, printed.Options}} {
		if len(pair[0]) == 0 {
			continue
		}
		var a, b any
		if json.Unmarshal(pair[0], &a) != nil || json.Unmarshal(pair[1], &b) != nil || !holds(a, b) {
			return ours, false
		}
	}
	ours.Value, ours.Options = printed.Value, printed.Options
	return ours, true
}

// items is a list of bans one by one, each without its message, which bans nothing.
func items(rule string, stated wire.Value) []string {
	var v any
	if json.Unmarshal(stated, &v) != nil {
		return nil
	}
	var out []string
	add := func(kind, member string, m any) {
		o, ok := m.(map[string]any)
		if s, text := m.(string); text {
			o, ok = map[string]any{member: s}, true
		}
		if !ok {
			return
		}
		o = maps.Clone(o)
		delete(o, "message")
		b, _ := json.Marshal(o)
		out = append(out, kind+string(b))
	}
	list, ok := v.([]any)
	if !ok {
		list = []any{v}
	}
	for _, m := range list {
		o, object := m.(map[string]any)
		switch {
		case rule == syntaxRule:
			add("", "selector", m)
		case object && (o["paths"] != nil || o["patterns"] != nil):
			for _, kind := range []string{"paths", "patterns"} {
				each, _ := o[kind].([]any)
				for _, item := range each {
					add(kind+" ", "name", item)
				}
			}
		default:
			add("paths ", "name", m)
		}
	}
	return out
}

// printedItems is the bans one print holds under a rule that runs. It is read from the print itself: an entry keeps
// only the first of several objects.
func printedItems(rule string, print wire.Result) []string {
	rules, err := printedRules([]wire.Result{print})
	args := rules[rule]
	if err != nil || len(args) < 2 {
		return nil
	}
	if level := string(args[0]); level == "0" || level == `"off"` {
		return nil
	}
	list, err := marshal(args[1:])
	if err != nil {
		return nil
	}
	return items(rule, wire.Value(list))
}

// beside is the entry of the plain key that holds a ban the project wrote without our mark: every print has to hold it.
func beside(ours wire.PresetEntry, rule string, plain []wire.Entry, prints []wire.Result) ([]wire.Entry, []string) {
	want := items(rule, ours.Options)
	if len(want) == 0 || len(plain) == 0 {
		return nil, nil
	}
	for _, print := range prints {
		got := printedItems(rule, print)
		if slices.ContainsFunc(want, func(w string) bool { return !slices.Contains(got, w) }) {
			return nil, nil
		}
	}
	var out []wire.Entry
	for _, entry := range plain {
		entry.Value, entry.Options = ours.Value, ours.Options
		out = append(out, entry)
	}
	return out, want
}

// named is the folders below a package's that the config's files and ignores name, which the print of one file in the
// package does not speak for.
func named(config []wire.Config, pkg string, packages []packageEntries) []string {
	var out []string
	for _, f := range config {
		for _, dir := range folders([]wire.Config{f}) {
			dir = path.Join(path.Dir(f.Path), dir)
			made := slices.ContainsFunc(strings.Split(dir, "/"), func(s string) bool { return slices.Contains(madeFolders, s) })
			own := slices.ContainsFunc(packages, func(p packageEntries) bool { return p.Folder == dir })
			if !made && !own && dir != pkg && under(dir, pkg) {
				out = append(out, dir)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// loosest is the one of theirs that stands lowest against ours. It is unknown where one of them cannot be compared and
// none is looser.
func loosest(ours wire.PresetEntry, theirs []wire.Entry) (wire.Entry, int, bool) {
	at, side, unknown := theirs[0], 0, false
	for i, entry := range theirs {
		entry = read(ours, entry)
		got, known := compareEntry(ours, entry)
		switch {
		case !known:
			unknown = true
		case got < 0:
			return entry, -1, true
		case i == 0 || got > side:
			at, side = entry, got
		}
	}
	return at, side, !unknown
}

func (e Eslint) compare(r compareRequest) compareResponse {
	out := compareResponse{Lines: []comparedLine{}, Missing: []missingRule{}, Unread: []unreadFile{}}
	file := ""
	if len(r.Own) == 1 {
		file = r.Own[0].Path
	}
	for _, pkg := range r.Packages {
		folders := []string{pkg.Folder}
		unread := func(why string) {
			out.Unread = append(out.Unread, unreadFile{File: file, Why: pkg.Folder + ": " + why})
		}
		unseen := func(why string) {
			out.Unseen = append(out.Unseen, unreadFile{File: file, Why: pkg.Folder + ": " + why})
		}
		prints := r.Printed[pkg.Folder]
		if len(prints) == 0 {
			unread("no config was printed")
			continue
		}
		have, err := e.inEffect(r, prints, pkg.Folder, pkg.Entries)
		if err != nil {
			unread(err.Error())
			continue
		}
		var placed map[string][]wire.Entry
		if ourPrints := r.Placed[pkg.Folder]; len(ourPrints) > 0 {
			if placed, err = e.inEffect(r, ourPrints, pkg.Folder, pkg.Entries); err != nil {
				unread(err.Error())
				continue
			}
		}
		// below is what is in effect in each folder the config names, nil where no file there was printed.
		below := map[string]map[string][]wire.Entry{}
		for _, dir := range named(r.Config, pkg.Folder, r.Packages) {
			below[dir] = nil
			if there := r.Printed[dir]; len(there) > 0 {
				if below[dir], err = e.inEffect(r, there, dir, pkg.Entries); err != nil {
					unread(err.Error())
				}
			}
			if below[dir] == nil && len(r.Printed[dir]) == 0 {
				unseen("the config names " + dir + ", and what is in effect there was not read")
			}
		}
		kinds := e.kinds(r, prints)
		kindsBelow := map[string][]map[string]wire.Entry{}
		for dir, there := range below {
			if there != nil {
				kindsBelow[dir] = e.kinds(r, r.Printed[dir])
			}
		}
		asked := map[string]bool{}
		matched := map[string][]string{}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			if ours.Off {
				continue
			}
			missing := func() {
				for _, rule := range ours.Rules {
					out.Missing = append(out.Missing, missingRule{Rule: rule, Folders: folders})
				}
			}
			want := ours.PresetEntry
			if printed := placed[ours.Key]; placed != nil {
				ok := len(printed) > 0 && printed[0].On
				if ok {
					want, ok = filled(want, printed[0])
				}
				if !ok {
					missing()
					continue
				}
			}
			found := have[ours.Key]
			if rule, _, ban := splitBan(ours.Key); ban && len(found) == 0 {
				var got []string
				found, got = beside(want, rule, have[rule], prints)
				matched[rule] = append(matched[rule], got...)
			}
			if len(found) == 0 || !found[0].On {
				if len(ours.Files) == 0 && len(ours.Exempt) == 0 {
					missing()
					continue
				}
				key := ours.Key
				rule, _, ban := splitBan(key)
				if ban {
					key = rule
				}
				if len(have[key]) == 0 && nowhere(r.Config, below, key) {
					missing()
					continue
				}
				looked, off, err := e.shownOff(r, prints, pkg.Folder, ours, key)
				switch {
				case err != nil:
					unread(err.Error())
				case off:
					looser := true
					for _, rule := range ours.Rules {
						out.Lines = append(out.Lines, comparedLine{File: file, Rule: rule, Folders: folders, Verdict: verdictWeaker, Looser: &looser,
							Ours: shownEntry(ours.Severity, ours.Value, ours.Options), Theirs: byKind(want, kinds, prints, theirsIn(want, found))})
					}
				case !looked:
					unseen("no file of the scope of " + ours.Key + " was looked at, so whether it holds there is not known")
				default:
					unseen("the config printed is for one file, and " + ours.Key + " does not hold in every file")
				}
				continue
			}
			theirs, side, known := loosest(want, found)
			say := func(line comparedLine) {
				line.File, line.Ours = file, shownEntry(ours.Severity, ours.Value, ours.Options)
				for _, rule := range ours.Rules {
					line.Rule = rule
					out.Lines = append(out.Lines, line)
				}
			}
			line := comparedLine{Folders: folders, Verdict: verdictCovered,
				Theirs: byKind(want, kinds, prints, shownEntry(theirs.Severity, theirs.Value, theirs.Options))}
			// thereIn is what a folder holds of ours, a ban without our mark under its plain rule as in the package.
			thereIn := func(dir string) []wire.Entry {
				rule, _, ban := splitBan(ours.Key)
				if !ban || len(below[dir][ours.Key]) > 0 {
					return below[dir][ours.Key]
				}
				held, _ := beside(want, rule, below[dir][rule], r.Printed[dir])
				return held
			}
			// Never covered where a folder the config names holds less, or holds what cannot be compared.
			var less, unlike []string
			for _, dir := range slices.Sorted(maps.Keys(below)) {
				if below[dir] == nil {
					continue
				}
				there := thereIn(dir)
				if len(there) == 0 || !there[0].On {
					less = append(less, dir)
				} else if _, at, ok := loosest(want, there); at < 0 {
					less = append(less, dir)
				} else if !ok {
					unlike = append(unlike, dir)
				}
			}
			looser := true
			// one line for the folders that hold one value
			sayIn := func(dirs []string, looser *bool) {
				folders, values := map[string][]string{}, map[string]map[string]any{}
				for _, dir := range dirs {
					value := byKind(want, kindsBelow[dir], r.Printed[dir], theirsIn(want, thereIn(dir)))
					data := jsonOf(value)
					// a folder that holds what the package does is in the package's line, where that one is weaker
					if (side < 0 || !known) && data == jsonOf(line.Theirs.(map[string]any)) {
						continue
					}
					folders[data], values[data] = append(folders[data], dir), value
				}
				for _, value := range slices.Sorted(maps.Keys(folders)) {
					say(comparedLine{Folders: folders[value], Verdict: verdictWeaker, Looser: looser, Theirs: values[value]})
				}
			}
			sayIn(less, &looser)
			sayIn(unlike, nil)
			if !known {
				// A difference with no direction.
				line.Verdict = verdictWeaker
			} else if side != 0 {
				looser := side < 0
				line.Looser = &looser
				line.Verdict = verdictStricter
				if looser {
					line.Verdict = verdictWeaker
				}
			} else if len(less)+len(unlike) > 0 {
				continue
			}
			say(line)
		}
		for _, key := range slices.Sorted(maps.Keys(have)) {
			theirs := have[key][0]
			// What stands beside our bans in the rule's list is the project's own.
			if ours := matched[key]; len(ours) > 0 {
				var rest []string
				for _, print := range prints {
					for _, item := range printedItems(key, print) {
						if !slices.Contains(ours, item) && !slices.Contains(rest, item) {
							rest = append(rest, item)
						}
					}
				}
				if len(rest) == 0 {
					continue
				}
				theirs.Value, theirs.Options = nil, nil
				if b, err := json.Marshal(rest); err == nil {
					theirs.Options = wire.Value(b)
				}
			}
			if theirs.On && !asked[key] {
				out.Lines = append(out.Lines, comparedLine{File: file, Folders: folders, Verdict: verdictExtra, Theirs: shownEntry(theirs.Severity, theirs.Value, theirs.Options)})
			}
		}
	}
	return netted(r, file, out)
}

// printsBy is what the plan for config gave, by the folder of the file each print is of, or why the prints are not
// all there. The plan prints one probe a step, in the order of the reading that Entries reads them by. half is each
// folder where one probe has a print and another none: the one that has would speak for both.
func printsBy(config []wire.Config, results []wire.Result) (out map[string][]wire.Result, half []string, why string) {
	var built []byte
	reads := 0
	if takesBuilt(config) {
		built, reads = builtText(results), 1
	}
	var runs []wire.Result
	for _, result := range results {
		if result.Kind == wire.KindRun {
			runs = append(runs, result)
		}
	}
	probes := readingOf(config, built, reads).issued
	if len(runs) < len(probes) {
		return nil, nil, fmt.Sprintf("%d were handed over and %d are asked for", len(runs), len(probes))
	}
	out = map[string][]wire.Result{}
	none := map[string]bool{}
	for i, probe := range probes {
		dir := path.Dir(probe)
		if dir == "." {
			dir = ""
		}
		// ESLint prints the word undefined, and exits 0, for a file no config object names
		if p := runs[i]; p.Exit != nil && *p.Exit == 0 && p.Stdout != nil && strings.TrimSpace(string(p.Stdout.Raw())) == "undefined" {
			none[dir] = true
			continue
		}
		out[dir] = append(out[dir], runs[i])
	}
	for _, dir := range slices.Sorted(maps.Keys(none)) {
		if len(out[dir]) > 0 {
			half = append(half, dir)
		}
	}
	return out, half, ""
}

// Compare holds what ESLint printed of the project's config, which is what the plugin's own plan for the config gave,
// against each package's entries. A print holds effective values and no lines, so an answer names the config file with
// line 0. With no print the config file is unread.
// What the same plan gave for the built file alone (req.BuiltResults) says what ESLint prints of the placed file with
// nothing of the project's: a rule's defaults are filled in there as in the project's print. With none, the print is
// held against the entries alone.
func (e Eslint) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	if len(req.Own) == 0 {
		return out, nil
	}
	r := compareRequest{ToolVersion: req.ToolVersion, Packages: req.Packages, Own: req.Own[:1]}
	for _, f := range req.Own {
		data := f.Data
		r.Config = append(r.Config, wire.Config{Path: f.Path, Data: &data})
		if strings.HasPrefix(path.Base(f.Path), "eslint.config.") && !strings.HasPrefix(path.Base(r.Own[0].Path), "eslint.config.") {
			r.Own = []wire.File{f}
		}
	}
	unread := func(why string) (wire.CompareResponse, error) {
		out.Unread = append(out.Unread, wire.Unread{File: r.Own[0].Path, Why: why})
		return out, nil
	}
	if !slices.ContainsFunc(req.Results, func(x wire.Result) bool { return x.Kind == wire.KindRun }) {
		return unread("no print of this config was handed over, and a config that is a program says nothing without one")
	}
	var why string
	if r.Printed, r.Half, why = printsBy(r.Config, req.Results); why != "" {
		return unread("prints of this config: " + why)
	}
	if len(req.BuiltResults) > 0 {
		var of []wire.Config
		for _, f := range req.Built {
			data := f.Data
			of = append(of, wire.Config{Path: f.Path, Data: &data})
		}
		if r.Placed, _, why = printsBy(of, req.BuiltResults); why != "" {
			return unread("prints of the built file: " + why)
		}
	}
	data, err := json.Marshal(e.compare(r))
	if err != nil {
		return out, err
	}
	return out, json.Unmarshal(data, &out)
}

// theirsIn is the project's whole value where there is what is in effect: "off" where the rule is off or set by
// nothing.
func theirsIn(want wire.PresetEntry, there []wire.Entry) map[string]any {
	switch {
	case len(there) == 0:
		return shownEntry("off", nil, nil)
	case !there[0].On:
		return shownEntry("off", there[0].Value, there[0].Options)
	}
	theirs, _, _ := loosest(want, there)
	return shownEntry(theirs.Severity, theirs.Value, theirs.Options)
}

func shownEntry(severity wire.Severity, value, options wire.Value) map[string]any {
	out := map[string]any{"severity": severity}
	if len(value) > 0 {
		out["value"] = json.RawMessage(value)
	}
	if len(options) > 0 {
		out["options"] = json.RawMessage(options)
	}
	return out
}

// compareEntry is where the project's entry stands against the rule book's: below 0 it is looser in some way, above
// 0 stricter in some way and looser in none, 0 the same. False is a difference with no direction.
func compareEntry(ours wire.PresetEntry, theirs wire.Entry) (int, bool) {
	sides := []int{}
	if ours.Severity != theirs.Severity {
		side := 1
		if theirs.Severity == wire.SeverityWarning {
			side = -1
		}
		sides = append(sides, side)
	}
	// ESLint prints a rule's default options beside what was set, and they are not known here: what the rule book does
	// not set cannot be judged.
	unknown := false
	for _, pair := range [][2]wire.Value{{ours.Value, theirs.Value}, {ours.Options, theirs.Options}} {
		if len(pair[0]) == 0 {
			unknown = unknown || len(pair[1]) > 0
			continue
		}
		var a, b any
		if json.Unmarshal(pair[0], &a) != nil || json.Unmarshal(pair[1], &b) != nil {
			unknown = true
			continue
		}
		side, known := compareValue(ours.Key, "", a, b)
		unknown = unknown || !known
		if known {
			sides = append(sides, side)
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

// compareValue is the same of one value. A direction is known of a number that is a limit: a lower one is stricter.
func compareValue(key, name string, ours, theirs any) (int, bool) {
	if a, ok := ours.(map[string]any); ok {
		b, ok := theirs.(map[string]any)
		if !ok {
			return 0, false
		}
		side, unknown := 0, false
		for _, member := range slices.Sorted(maps.Keys(a)) {
			got, known := compareValue(key, member, a[member], b[member])
			switch {
			case !known:
				unknown = true
			case got < 0:
				return -1, true
			case got > 0:
				side = got
			}
		}
		// A member the rule book does not write may loosen the rule.
		for member := range b {
			_, said := a[member]
			unknown = unknown || !said
		}
		return side, !unknown
	}
	if reflect.DeepEqual(ours, theirs) {
		return 0, true
	}
	a, aok := ours.(float64)
	b, bok := theirs.(float64)
	limit := key == "complexity" || strings.HasPrefix(key, "max-") && (name == "" || name == "max")
	if !aok || !bok || !limit {
		return 0, false
	}
	if b > a {
		return -1, true
	}
	return 1, true
}

// nowhere says whether no print under a folder the config names holds the rule, and no file of the project's config
// names it.
func nowhere(config []wire.Config, below map[string]map[string][]wire.Entry, key string) bool {
	for _, there := range below {
		if len(there[key]) > 0 {
			return false
		}
	}
	return !slices.ContainsFunc(config, func(f wire.Config) bool {
		return f.Data != nil && !placed(f.Path) && strings.Contains(f.Data.Text(), key)
	})
}

// shownOff says whether a probed file lies in the entry's scope, and whether one that does shows the rule off or not at
// all.
func (e Eslint) shownOff(r compareRequest, prints []wire.Result, folder string, ours packageEntry, key string) (looked, off bool, err error) {
	for i, probe := range probes {
		if i >= len(prints) || !inScope(ours.Files, ours.Exempt, path.Join(folder, probe)) {
			continue
		}
		looked = true
		one, err := e.printed(wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: r.ToolVersion, Config: r.Config, Have: prints[:i+1]}, Target: "source"})
		if err != nil {
			return false, false, err
		}
		off = off || !slices.ContainsFunc(one.Entries, func(x wire.Entry) bool { return x.Key == key && x.On })
	}
	return looked, off, nil
}
