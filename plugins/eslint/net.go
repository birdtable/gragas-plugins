package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// net.go is what check hears of an object the read cannot follow: no print shows what its rules do in its files. A rule
// that is on and that such an object sets below error says so in its options, which then differ from the rule book's,
// and check calls the rule not judged.

// notJudgedFor is the member a rule's options carry what was not followed under.
const notJudgedFor = "scope.notJudgedFor"

// typeScriptFiles is what notJudgedFor names a rule under that is set otherwise for TypeScript files.
const typeScriptFiles = "**/*.ts"

// quietRules is each rule that such an object sets to anything but "error" or 2, by its key in the object's rules, with
// what of those objects was not followed.
func quietRules(config []wire.Config) map[string][]string {
	return quietBeside(config, unseen(config))
}

// quietBeside is quietRules where what unseen says of the config is in hand.
func quietBeside(config []wire.Config, whole []string) map[string][]string {
	out := map[string][]string{}
	unfollowed(config, whole, func(text, code string, from, to int, named []string) {
		quietIn(text[from:to], code[from:to], func(_ int, rule, _ string) { out[rule] = append(out[rule], named...) })
	})
	return out
}

// quietObjects is, by the rule's key and in the config's order, each value such an object sets it to below error,
// with what every object around its rules says of its files, as written and from the outermost in: the last object
// wins, each of those members moves where, and extends splits them over two objects.
func quietObjects(config []wire.Config, whole []string) map[string][]map[string]any {
	out := map[string][]map[string]any{}
	for _, f := range config {
		// One rules object is met again from each object around it that names something.
		taken := map[string]bool{}
		unfollowed([]wire.Config{f}, whole, func(text, code string, from, to int, named []string) {
			quietIn(text[from:to], code[from:to], func(at int, rule, value string) {
				here := fmt.Sprint(from+at, rule, value)
				if taken[here] {
					return
				}
				taken[here] = true
				one := map[string]any{"value": value}
				if where := around(text, code, from+at); len(where) > 0 {
					one["where"] = where
				}
				out[rule] = append(out[rule], one)
			})
		})
	}
	return out
}

// around is each such member of every object that holds at, from the outermost in.
func around(text, code string, at int) []string {
	var out []string
	for from := range at {
		if code[from] != '{' {
			continue
		}
		if end := closing(code, from); end > at {
			scope := whereOf(text[from:end+1], code[from:end+1])
			for _, name := range []string{"basePath", "files", "ignores"} {
				if member := scope[name]; member != "" {
					out = append(out, member)
				}
			}
		}
	}
	return out
}

// scopeMember is a member of a config object that says which files it is for.
var scopeMember = regexp.MustCompile(`^["']?(files|ignores|basePath)\b`)

// whereOf is each such member of an object, by its name, with its blanks as one space.
func whereOf(object, code string) map[string]string {
	out := map[string]string{}
	depth, start := 0, 1
	for i := 1; i < len(code); i++ {
		switch c := code[i]; {
		case i < len(code)-1 && strings.IndexByte("{[(", c) >= 0:
			depth++
		case i < len(code)-1 && strings.IndexByte("}])", c) >= 0:
			depth--
		case depth == 0 && (i == len(code)-1 || c == ','):
			member := strings.Join(strings.Fields(object[start:i]), " ")
			if m := scopeMember.FindStringSubmatch(member); m != nil {
				out[m[1]] = member
			}
			start = i + 1
		}
	}
	return out
}

// hiddenBeside is each pattern unseen names whose object may set a rule that is not written out in it.
func hiddenBeside(config []wire.Config, whole []string) []string {
	var out []string
	unfollowed(config, whole, func(_, code string, from, to int, named []string) {
		if hidesRules(code[from:to], withoutObjects(code[from:to], code[from:to])) {
			out = append(out, named...)
		}
	})
	slices.Sort(out)
	return slices.Compact(out)
}

// unfollowed gives each object that itself names something unseen says of the config: its file's text and masked text,
// where it stands in them, and what it names.
func unfollowed(config []wire.Config, whole []string, each func(text, code string, from, to int, named []string)) {
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := plainKeys(written(f))
		code := masked(text)
		for from := range len(code) {
			if code[from] != '{' {
				continue
			}
			end := closing(code, from)
			if end < 0 {
				continue
			}
			object := text[from : end+1]
			alone := []wire.Config{{Path: f.Path, Data: &wire.Bytes{Data: []byte(withoutObjects(object, code[from:end+1]))}}}
			named := slices.DeleteFunc(unseen(alone), func(s string) bool { return !slices.Contains(whole, s) })
			if len(named) > 0 {
				each(text, code, from, end+1, named)
			}
		}
	}
}

// withoutObjects is an object's text with what the objects inside it hold blanked, so that only its own keys are read.
func withoutObjects(object, code string) string {
	out := []byte(object)
	depth := 0
	for i := range len(code) {
		if code[i] == '}' {
			depth--
		}
		if depth > 1 {
			out[i] = ' '
		}
		if code[i] == '{' {
			depth++
		}
	}
	return string(out)
}

// offValue and warnValue are a rule's value that switches it off or sets it to warn.
var (
	offValue  = regexp.MustCompile(`^\[?\s*(?:"off"|'off'|0)\s*(?:[,\]]|$)`)
	warnValue = regexp.MustCompile(`^\[?\s*(?:"warn"|'warn'|1)\s*(?:[,\]]|$)`)
	warnAlone = regexp.MustCompile(`^\[?\s*(?:"warn"|'warn'|1)\s*,?\s*\]?$`)
)

// quietValues is each value that such an object sets a rule to below error, by the rule's key.
func quietValues(config []wire.Config, whole []string) map[string][]string {
	out := map[string][]string{}
	unfollowed(config, whole, func(text, code string, from, to int, named []string) {
		quietIn(text[from:to], code[from:to], func(_ int, rule, value string) { out[rule] = append(out[rule], value) })
	})
	return out
}

// looserThan says whether one of values is known to hold less than severity: nil where none is.
func looserThan(severity wire.Severity, values []string) *bool {
	if !slices.ContainsFunc(values, func(v string) bool {
		return offValue.MatchString(v) || severity == wire.SeverityError && warnValue.MatchString(v)
	}) {
		return nil
	}
	looser := true
	return &looser
}

// quietIn gives each rule that a written out rules object within object sets below error, what it is set to, and where
// in object those rules open.
func quietIn(object, code string, each func(at int, rule, value string)) {
	for _, open := range rulesAt.FindAllStringIndex(object, -1) {
		end := closing(code, open[1]-1)
		if end < 0 {
			continue
		}
		depth, start := 0, open[1]
		for i := open[1]; i <= end; i++ {
			switch c := code[i]; {
			case i < end && strings.IndexByte("{[(", c) >= 0:
				depth++
			case i < end && strings.IndexByte("}])", c) >= 0:
				depth--
			case depth == 0 && (i == end || c == ','):
				key, value, ok := strings.Cut(strings.TrimSpace(object[start:i]), ":")
				if ok && !atError.MatchString(strings.TrimSpace(value)) {
					rule := strings.Trim(strings.TrimSpace(key), "\"'`")
					each(open[1]-1, rule, strings.TrimSpace(value))
				}
				start = i + 1
			}
		}
	}
}

// netted adds a line to compare's answer for each rule of the entries that is on and that quietRules names, with no
// looser. A rule that has a weaker line already needs none. An object that may hold more than is written out in it
// makes the config unread.
func netted(r compareRequest, file string, out compareResponse) compareResponse {
	whole := unseen(r.Config)
	for _, pattern := range hiddenBeside(r.Config, whole) {
		out.Unseen = append(out.Unseen, unreadFile{File: file, Why: "the config names " + pattern + ", which no print answers, and what is set there is not written out"})
	}
	for _, pattern := range ignoredBeside(r.Config, whole) {
		out.Unseen = append(out.Unseen, unreadFile{File: file, Why: "the config ignores " + pattern + ", and no print shows what is off there"})
	}
	for _, dir := range r.Half {
		if dir == "" {
			dir = "the root"
		}
		out.Unseen = append(out.Unseen, unreadFile{File: file, Why: "under " + dir + " no config is printed for some files, so what holds for them is not compared"})
	}
	expressions, unsure := notFollowed(r.Config)
	for _, expression := range expressions {
		out.Unseen = append(out.Unseen, unreadFile{File: file, Why: "the config holds " + expression + ", which is not followed, so it may switch a rule off for some files"})
	}
	if len(out.Unseen) > 0 {
		out.Lines = slices.DeleteFunc(out.Lines, func(l comparedLine) bool { return l.Verdict == verdictCovered })
	}
	// A prefix that is registered otherwise says nothing of the rules of other prefixes, nor of the core's.
	for _, prefix := range prefixesOfOurs(r, unsure) {
		out.Unseen = append(out.Unseen, unreadFile{File: file, Why: "the config registers " + prefix + " from something other than the package of that name, so its rules may not be the ones ours names"})
		out.Lines = slices.DeleteFunc(out.Lines, func(l comparedLine) bool { return l.Verdict == verdictCovered && prefixOf(l.Rule) == prefix })
	}
	quiet := quietBeside(r.Config, whole)
	values, looser := quietValues(r.Config, whole), map[string]*bool{}
	objects := quietObjects(r.Config, whole)
	folders, written, taken := map[string][]string{}, map[string][]map[string]any{}, map[string]bool{}
	for _, pkg := range r.Packages {
		for _, ours := range pkg.Entries {
			key := ours.Key
			if rule, _, ban := splitBan(key); ban {
				key = rule
			}
			// Where ours only warns, "warn" with no options is the same setting. A rule on trial is held at any warn: its
			// options are judged by the prints, as those of an error are.
			held := warnAlone
			if ours.Trial {
				held = warnValue
			}
			warns := ours.Trial || ours.Severity == wire.SeverityWarning
			same := warns && len(values[key]) > 0 && !slices.ContainsFunc(values[key], func(v string) bool { return !held.MatchString(v) })
			if ours.Off || len(quiet[key]) == 0 || same {
				continue
			}
			for _, rule := range ours.Rules {
				// A rule missing in the package is said so: a line here, once recorded, would explain that away.
				if slices.ContainsFunc(out.Missing, func(m missingRule) bool { return m.Rule == rule && slices.Contains(m.Folders, pkg.Folder) }) {
					continue
				}
				if l := looserThan(ours.Severity, values[key]); l != nil {
					looser[rule] = l
				}
				if !slices.Contains(folders[rule], pkg.Folder) {
					folders[rule] = append(folders[rule], pkg.Folder)
				}
				if !taken[rule+" "+key] {
					taken[rule+" "+key] = true
					written[rule] = append(written[rule], objects[key]...)
				}
			}
		}
	}
	// A rule that is off or set otherwise somewhere is not covered.
	out.Lines = slices.DeleteFunc(out.Lines, func(l comparedLine) bool { return l.Verdict == verdictCovered && folders[l.Rule] != nil })
	for _, rule := range slices.Sorted(maps.Keys(folders)) {
		out.Lines = append(out.Lines, comparedLine{File: file, Rule: rule, Folders: folders[rule], Verdict: verdictWeaker, Looser: looser[rule],
			Theirs: map[string]any{"written": written[rule]}})
	}
	return out
}

// unlike says whether two entries of a rule that is on stand at one strength and are set otherwise.
func unlike(a, b wire.Entry) bool {
	return a.On && b.On && strength(a) == strength(b) && (!bytes.Equal(a.Options, b.Options) || !bytes.Equal(a.Value, b.Value))
}

// typedOtherwise adds to differ, under the TypeScript files, each rule that the two kinds' prints hold at one strength
// and set otherwise: merged keeps the JavaScript print's. A rule read from the TypeScript print alone has nothing to differ.
func typedOtherwise(js, ts []wire.Entry, differ map[string][]string) error {
	held := map[string]wire.Entry{}
	for _, e := range js {
		held[e.Key] = e
	}
	for _, e := range ts {
		typed, err := readsTyped(e.Key)
		if err != nil {
			return err
		}
		if at, ok := held[e.Key]; ok && !typed && !typeScriptAlone(e.Key) && unlike(at, e) {
			differ[e.Key] = append(differ[e.Key], typeScriptFiles)
		}
	}
	return nil
}

// bare is a config that takes the built file and adds nothing to it, read as written has it: every
// setting ESLint prints for such a config is the built file's.
var bare = regexp.MustCompile(`^\s*import\s+([\w$]+)\s+from\s+["']` + regexp.QuoteMeta(builtTarget) + `["'];?\s*export\s+default\s+(?:\[\s*\.\.\.([\w$]+)\s*,?\s*\]|([\w$]+))\s*;?\s*$`)

// addsNothing says whether each of the project's own config files is bare.
func addsNothing(config []wire.Config) bool {
	for _, f := range config {
		if f.Data == nil || f.Path == builtRead {
			continue
		}
		m := bare.FindStringSubmatch(written(f))
		if m == nil || m[1] != m[2]+m[3] {
			return false
		}
	}
	return true
}

// ownText is the text of the project's own config files, the built file left out.
func ownText(config []wire.Config) string {
	var out strings.Builder
	for _, f := range config {
		if f.Data != nil && f.Path != builtRead {
			out.WriteString(written(f) + "\n")
		}
	}
	return out.String()
}

// withNotJudged adds notJudgedFor to the options of each entry that is on. It names the patterns that quietRules has
// for the rule, where the project's own text names the rule too, and what differ has for the entry, unless the project
// adds nothing to the built file: what the prints hold apart is then the release's, and otherwise the read can't tell.
func withNotJudged(config []wire.Config, whole []string, resp wire.EntriesResponse, differ map[string][]string) (wire.EntriesResponse, error) {
	quiet, own, release := quietBeside(config, whole), ownText(config), addsNothing(config)
	for n, entry := range resp.Entries {
		rule := entry.Key
		if base, _, ban := splitBan(rule); ban {
			rule = base
		}
		var named []string
		if strings.Contains(own, rule) {
			named = append(named, quiet[rule]...)
		}
		if !release {
			named = append(named, differ[entry.Key]...)
		}
		if !entry.On || len(named) == 0 {
			continue
		}
		slices.Sort(named)
		options, err := membersOf(entry)
		if err != nil {
			return resp, err
		}
		// a value beside the member would rank as the preset's own, so it goes under the options with it
		if len(entry.Value) > 0 {
			options[keptOptions], resp.Entries[n].Value = json.RawMessage(entry.Value), nil
		}
		if options[notJudgedFor], err = marshal(slices.Compact(named)); err != nil {
			return resp, err
		}
		b, err := marshal(options)
		if err != nil {
			return resp, err
		}
		resp.Entries[n].Options = wire.Value(b)
	}
	return resp, nil
}

// membersOf is an entry's options as an object that a member can be added to; a text or a list is kept under keptOptions.
func membersOf(entry wire.Entry) (map[string]json.RawMessage, error) {
	out := map[string]json.RawMessage{}
	if o := strings.TrimSpace(string(entry.Options)); strings.HasPrefix(o, "{") {
		if err := json.Unmarshal(entry.Options, &out); err != nil {
			return nil, plugin.Unreadablef("/have", "the options of %s are not an object: %v", entry.Key, err)
		}
	} else if o != "" && o != "null" {
		out[keptOptions] = json.RawMessage(entry.Options)
	}
	return out, nil
}

// prefixOf is the plugin's prefix of a rule's name, none for a core rule.
func prefixOf(rule string) string {
	at := strings.LastIndex(rule, "/")
	if at < 0 {
		return ""
	}
	return rule[:at]
}

// prefixesOfOurs is each prefix of a rule of the entries that unsure holds; "*" there is every prefix.
func prefixesOfOurs(r compareRequest, unsure []string) []string {
	var out []string
	for _, pkg := range r.Packages {
		for _, ours := range pkg.Entries {
			for _, rule := range ours.Rules {
				if p := prefixOf(rule); p != "" && (slices.Contains(unsure, p) || slices.Contains(unsure, "*")) {
					out = append(out, p)
				}
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
