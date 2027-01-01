package main

import (
	"encoding/json"
	"errors"
	"maps"
	"path"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// Compare holds each setting of the project's own config, and of the files it imports, against the entry. cspell
// prints no config in effect, so the files are what is read. Ours is what the entry says; the built file answers one
// question only: whether the tool is given it.

// defaultMinWordLength is the shortest word cspell checks when no config says.
const defaultMinWordLength = 4

// ask is the check the entries ask for: one entry, the rules of every package's and the folders.
type ask struct {
	entry   wire.PresetEntry
	rules   []string
	folders []string
	options map[string]any
}

func asked(packages []wire.BuildPackage) (ask, bool) {
	var a ask
	found, fromRoot := false, false
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off || e.Key != entryKey {
				continue
			}
			if !found || pkg.Folder == "" && !fromRoot {
				a.entry, found, fromRoot = e.PresetEntry, true, pkg.Folder == ""
			}
			a.rules = union(a.rules, e.Rules)
			a.folders = union(a.folders, []string{pkg.Folder})
		}
	}
	// The root takes in every folder.
	if fromRoot || slices.Contains(a.folders, "") {
		a.folders = []string{}
	}
	a.options = map[string]any{}
	if plugin.Given(a.entry.Options) {
		// Options that are no mapping are build's to refuse.
		_ = json.Unmarshal(a.entry.Options, &a.options)
	}
	return a, found
}

// Compare says how each setting of the project's files stands against the entry.
func (Cspell) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	a, on := asked(req.Packages)
	if on && !gives(req.Built, a) {
		for _, rule := range a.rules {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: a.folders})
		}
	}

	read := map[string]bool{}
	lists := askedLists(req.Packages)
	out.Missing = append(out.Missing, missingLists(req.Built, lists)...)
	var visit func(i int, deeper bool)
	visit = func(i int, deeper bool) {
		f := req.Own[i]
		p, err := parseConfig(wire.Config{Path: f.Path, Data: &f.Data}, i)
		if err != nil {
			read[f.Path] = true
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: why(err)})
			return
		}
		read[f.Path] = true
		for _, name := range p.imports {
			if name == builtPath {
				continue
			}
			j := slices.IndexFunc(req.Own, func(f wire.File) bool { return f.Path == name })
			switch {
			case j < 0 || !deeper:
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it imports " + name + ", which is not read"})
			case !read[name]:
				visit(j, false)
			}
		}
		at := keyLines(f)
		out.Lines = append(out.Lines, takenOut(lists, f.Path, p.keys, at)...)
		if !on {
			return
		}
		for _, k := range slices.Sorted(maps.Keys(p.keys)) {
			verdict, ours, unread := judge(a, k, p.keys[k])
			if unread != "" {
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: unread})
			}
			if verdict == "" {
				continue
			}
			line := wire.CompareLine{File: f.Path, Line: at[k][0], EndLine: at[k][1], Folders: a.folders,
				Verdict: verdict, Ours: value(ours), Theirs: value(p.keys[k])}
			if verdict == wire.VerdictWeaker || verdict == wire.VerdictStricter {
				looser := verdict == wire.VerdictWeaker
				line.Looser = &looser
			}
			if verdict == wire.VerdictExtra {
				line.Ours, line.Folders = nil, []string{}
				out.Lines = append(out.Lines, line)
				continue
			}
			for _, rule := range a.rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
	}
	if _, i, found := winningConfig(req.Own); found {
		visit(i, true)
	}
	for _, f := range req.Own {
		if !read[f.Path] {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "cspell does not read it through a config it finds at the root"})
		}
	}
	return out, nil
}

// askedLists is every list a package asks for, each key once, with the rules and folders that ask.
func askedLists(packages []wire.BuildPackage) []ask {
	var out []ask
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off || !strings.HasPrefix(e.Key, listedPrefix) {
				continue
			}
			i := slices.IndexFunc(out, func(a ask) bool { return a.entry.Key == e.Key })
			if i < 0 {
				out, i = append(out, ask{entry: e.PresetEntry}), len(out)
			}
			out[i].rules = union(out[i].rules, e.Rules)
			out[i].folders = union(out[i].folders, []string{pkg.Folder})
		}
	}
	for i := range out {
		if slices.Contains(out[i].folders, "") {
			out[i].folders = []string{}
		}
	}
	return out
}

// missingLists is the rules whose list the built file does not give.
func missingLists(built []wire.File, lists []ask) []wire.MissingRule {
	given := map[string]listed{}
	for _, f := range built {
		if path.Base(f.Path) != presetName {
			continue
		}
		if keys, err := parseJSONC(f.Data.Text()); err == nil && keys["enabled"] != false {
			all, _ := listedIn(keys["overrides"])
			if !same(keys["reporters"], reportersOf(all)) {
				continue
			}
			for _, l := range all {
				given[listedPrefix+l.Name] = l
			}
		}
	}
	var out []wire.MissingRule
	for _, a := range lists {
		want, err := listedEntry(a.entry, "")
		got, found := given[a.entry.Key]
		if err == nil && found && slices.Equal(got.Files, want.Files) && slices.Equal(got.Words, want.Words) {
			continue
		}
		for _, rule := range a.rules {
			out = append(out, wire.MissingRule{Rule: rule, Folders: a.folders})
		}
	}
	return out
}

// takenOut is the settings of one own file that take listed words out of the check.
func takenOut(lists []ask, file string, keys map[string]any, at map[string][2]int) []wire.CompareLine {
	var out []wire.CompareLine
	for _, a := range lists {
		l, err := listedEntry(a.entry, "")
		if err != nil {
			continue
		}
		for _, k := range []string{"enableFiletypes", "enabled", "enabledFileTypes", "enabledLanguageIds", "files", "flagWords",
			"ignorePaths", "ignoreRegExpList", "ignoreWords", "includeRegExpList", "maxDuplicateProblems", "maxFileSize"} {
			v, set := keys[k]
			if !set || !takes(l, k, v) {
				continue
			}
			looser := true
			for _, rule := range a.rules {
				out = append(out, wire.CompareLine{File: file, Line: at[k][0], EndLine: at[k][1], Rule: rule, Folders: a.folders,
					Verdict: wire.VerdictWeaker, Looser: &looser, Ours: value(l.Words), Theirs: value(v)})
			}
		}
	}
	return out
}

// takes is whether the setting k takes a word of l out. Where that cannot be told from the words, any setting that
// narrows what is checked does.
func takes(l listed, k string, v any) bool {
	list, _ := v.([]any)
	switch k {
	case "enabled":
		return v == false
	case "enabledFileTypes":
		types, _ := v.(map[string]any)
		return len(types) > 0
	case "maxFileSize":
		return v != nil
	case "maxDuplicateProblems":
		n, ok := number(v)
		return ok && n < 1
	case "ignoreWords", "flagWords":
		return slices.ContainsFunc(list, func(x any) bool {
			s, _ := x.(string)
			if k == "flagWords" {
				word, out := strings.CutPrefix(s, "!")
				return out && l.holds(word)
			}
			return l.holds(s)
		})
	}
	return len(list) > 0
}

// gives is whether the built file turns the check on in the language asked.
func gives(built []wire.File, a ask) bool {
	var language string
	_ = json.Unmarshal(a.entry.Value, &language)
	for _, f := range built {
		if path.Base(f.Path) != presetName {
			continue
		}
		keys, err := parseJSONC(f.Data.Text())
		return err == nil && keys["enabled"] != false && keys[entryKey] == language
	}
	return false
}

// judge is the verdict of one setting of a project's config, and what the entry says there. A setting that says
// nothing of what is checked has no verdict; one that cannot be ranked says why.
func judge(a ask, key string, theirs any) (verdict wire.Verdict, ours any, unread string) {
	ours, asks := a.options[key]
	if key == entryKey {
		var language string
		_ = json.Unmarshal(a.entry.Value, &language)
		ours, asks = language, true
	}
	if key == "enabled" {
		if theirs == false {
			return wire.VerdictWeaker, true, ""
		}
		return wire.VerdictCovered, true, ""
	}
	if asks && same(ours, theirs) {
		return wire.VerdictCovered, ours, ""
	}
	switch key {
	case entryKey:
		text, _ := theirs.(string)
		list := languages(text)
		if v := varieties(ours.(string), list); v != "" {
			return v, ours, ""
		}
		// A list that holds ours and more accepts the words of each.
		if len(list) > 1 && slices.Contains(list, ours.(string)) {
			return wire.VerdictWeaker, ours, ""
		}
		return "", nil, "language is not the rulebook's, and which is tighter cannot be told"
	case "words", "userWords", "ignoreWords", "dictionaries", "dictionaryDefinitions", "noSuggestDictionaries":
		return wire.VerdictExtra, nil, ""
	case "flagWords":
		// !word takes a listed word out.
		if list, is := theirs.([]any); is && slices.ContainsFunc(list, func(v any) bool { s, _ := v.(string); return strings.HasPrefix(s, "!") }) {
			return wire.VerdictWeaker, ours, ""
		}
		return wire.VerdictStricter, ours, ""
	case "ignorePaths", "ignoreRegExpList", "includeRegExpList", "files", "enabledLanguageIds", "enabledFileTypes", "enableFiletypes":
		if list, is := theirs.([]any); is && len(list) == 0 {
			return "", nil, ""
		}
		return wire.VerdictWeaker, ours, ""
	case "allowCompoundWords", "ignoreRandomStrings":
		if theirs == true {
			return wire.VerdictWeaker, ours, ""
		}
		return wire.VerdictStricter, ours, ""
	case "caseSensitive":
		if theirs == true {
			return wire.VerdictStricter, ours, ""
		}
		if ours == true {
			return wire.VerdictWeaker, ours, ""
		}
		return wire.VerdictCovered, ours, ""
	case "minWordLength":
		held, set := number(ours)
		if !set {
			held = defaultMinWordLength
		}
		return ranked(theirs, held, true, key)
	case "maxNumberOfProblems", "maxDuplicateProblems", "maxFileSize":
		held, set := number(ours)
		if !set {
			return wire.VerdictWeaker, ours, ""
		}
		return ranked(theirs, held, false, key)
	}
	if asks {
		return "", nil, key + " is not the rulebook's, and which is tighter cannot be told"
	}
	return wire.VerdictExtra, nil, ""
}

// languages is the names a language setting lists, split as cspell splits them.
func languages(text string) []string {
	return strings.FieldsFunc(text, func(r rune) bool { return unicode.IsSpace(r) || r == ',' || r == ';' || r == '|' })
}

// localeForm is a locale as cspell names one: two letters of a language, then a script of four and a region of two, each
// one optional, in either case. "-" or "_" stands before a script, so that a word such as "french" is no locale.
var localeForm = regexp.MustCompile(`^(?i)([a-z]{2})(?:[-_][a-z]{4})?(?:[-_]?[a-z]{2})?$`)

// languageOf is the language a locale is a variety of, "" where the name has no form cspell reads.
func languageOf(name string) string {
	m := localeForm.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return strings.ToLower(m[1])
}

// varieties is the verdict of the languages a project names against the one asked: held where each is a variety of it,
// which one being the project's choice, and weaker where another language stands in its place or beside it. "" where
// none is named, or one of the names has no form cspell reads.
func varieties(ours string, theirs []string) wire.Verdict {
	want := languageOf(ours)
	if want == "" || len(theirs) == 0 {
		return ""
	}
	verdict := wire.VerdictCovered
	for _, name := range theirs {
		switch languageOf(name) {
		case "":
			return ""
		case want:
		default:
			verdict = wire.VerdictWeaker
		}
	}
	return verdict
}

// ranked is the verdict of a number against the one held: more is looser where moreIsLooser, and tighter otherwise.
func ranked(theirs any, held float64, moreIsLooser bool, key string) (wire.Verdict, any, string) {
	n, ok := number(theirs)
	switch {
	case !ok:
		return "", nil, key + " is not a number"
	case n == held:
		return wire.VerdictCovered, held, ""
	case (n > held) == moreIsLooser:
		return wire.VerdictWeaker, held, ""
	}
	return wire.VerdictStricter, held, ""
}

// number is a config's number, as either of its readers gives it.
func number(v any) (float64, bool) {
	switch v := v.(type) {
	case json.Number:
		n, err := v.Float64()
		return n, err == nil
	case float64:
		return v, true
	case int:
		return float64(v), true
	}
	return 0, false
}

// same is whether two values are written the same.
func same(a, b any) bool {
	x, errX := json.Marshal(a)
	y, errY := json.Marshal(b)
	if errX != nil || errY != nil {
		return false
	}
	var p, q any
	return json.Unmarshal(x, &p) == nil && json.Unmarshal(y, &q) == nil && reflect.DeepEqual(p, q)
}

// value is v as a value of an answer; nil, or what does not marshal, is none.
func value(v any) wire.Value {
	if v == nil {
		return nil
	}
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

// why is a refusal in its own words, without where it points in a request this one is not.
func why(err error) string {
	var refused *wire.Error
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}

// keyLines is the first and last line of each key of a config parseConfig has read. JSON without its comments is
// YAML too, so one reader places both.
func keyLines(f wire.File) map[string][2]int {
	text := f.Data.Text()
	if ext := strings.ToLower(path.Ext(f.Path)); ext != ".yaml" && ext != ".yml" {
		text = strings.ReplaceAll(plainJSON(text), "\t", " ")
	}
	out := map[string][2]int{}
	var doc yaml.Node
	if yaml.Unmarshal([]byte(text), &doc) != nil || len(doc.Content) != 1 {
		return out
	}
	top := doc.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		k := top.Content[i]
		out[k.Value] = [2]int{k.Line, max(k.Line, lastLine(top.Content[i+1]))}
	}
	return out
}

func lastLine(n *yaml.Node) int {
	last := n.Line
	for _, c := range n.Content {
		last = max(last, lastLine(c))
	}
	return last
}
