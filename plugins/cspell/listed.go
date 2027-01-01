package main

import (
	"bytes"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A rule may list words for some files alone. It is one entry, flagWords/<name>, whose options are the files and the
// words. cspell takes them as an override of the built file, and adds the lists of two overrides of one file.

const (
	listedPrefix = "flagWords/"
	// listedRoot is the project's root as the built file names it. cspell matches an override's globs below the
	// folder of the file they are in, unless globRoot says another.
	listedRoot = "../../.."
)

type listed struct {
	Name  string   `json:"id"`
	Files []string `json:"filename"`
	Words []string `json:"flagWords"`
}

var (
	listedName = regexp.MustCompile(`^[a-z0-9]+([.-][a-z0-9]+)*$`)
	// cspell finds no listed name of two words, and reads !, * and : in a list as more than a word.
	listedWord = regexp.MustCompile(`^[\p{L}\p{N}]+([_.-][\p{L}\p{N}]+)*$`)
	// A glob of one meaning to cspell and to covers: *, ** and a list in braces, below the project's root.
	listedGlob = regexp.MustCompile(`^([A-Za-z0-9_*.{},-]+/)+[A-Za-z0-9_*.{},-]+$`)
	// covers reads one level of braces.
	nestedBraces = regexp.MustCompile(`\{[^}]*\{`)
)

// listedEntry is the list an entry asks for.
func listedEntry(e wire.PresetEntry, at string) (listed, error) {
	l := listed{Name: strings.TrimPrefix(e.Key, listedPrefix)}
	if !listedName.MatchString(l.Name) {
		return l, plugin.Refusedf(at+"/key", "%s names its list with lower-case letters, digits, dots and dashes", e.Key)
	}
	if e.Off {
		return l, nil
	}
	if e.Severity != wire.SeverityError {
		return l, plugin.Refusedf(at+"/severity", "cspell reports every word as an error, and %s asks %q", e.Key, e.Severity)
	}
	var options struct {
		Files []string `json:"files"`
		Words []string `json:"words"`
	}
	d := json.NewDecoder(bytes.NewReader(e.Options))
	d.DisallowUnknownFields()
	if !plugin.Given(e.Options) || d.Decode(&options) != nil || len(options.Files) == 0 || len(options.Words) == 0 {
		return l, plugin.Refusedf(at+"/options", "the options of %s are files and words, each a list with something in it", e.Key)
	}
	for _, f := range options.Files {
		if !listedGlob.MatchString(f) || nestedBraces.MatchString(f) || slices.Contains(strings.Split(f, "/"), "..") {
			return l, plugin.Refusedf(at+"/options", "%q is no glob of %s: write it from the project's root with a /, as **/*.go", f, e.Key)
		}
	}
	for _, w := range options.Words {
		if !listedWord.MatchString(w) {
			return l, plugin.Refusedf(at+"/options", "cspell cannot list %q: a listed word is one word, with no space", w)
		}
	}
	l.Files, l.Words = options.Files, options.Words
	return l, nil
}

// listedIn is the overrides of the built file, which holds nothing of an override but its lists.
func listedIn(v any) ([]listed, bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, false
	}
	var out []listed
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if d.Decode(&out) != nil {
		return nil, false
	}
	for _, l := range out {
		if !listedName.MatchString(l.Name) {
			return nil, false
		}
	}
	return out, true
}

// reportersOf is the reporters the built file names for its lists: cspell's own report, and the placed reporter, which
// fails a run on a comment that hides words in a listed file.
func reportersOf(lists []listed) []any {
	var globs []string
	for _, l := range lists {
		for _, f := range l.Files {
			globs = append(globs, globPattern(f).String())
		}
	}
	return []any{"default", []any{"./" + reporterName, map[string][]string{"lists": globs}}}
}

// covers is whether the list holds in file, a path from the project's root.
func (l listed) covers(file string) bool {
	return slices.ContainsFunc(l.Files, func(glob string) bool { return globPattern(glob).MatchString(file) })
}

// holds is whether the list has word, in any case, as cspell matches it.
func (l listed) holds(word string) bool {
	return slices.ContainsFunc(l.Words, func(w string) bool { return strings.EqualFold(w, word) })
}

var braces = regexp.MustCompile(`\\\{[^{}]*\\\}`)

func globPattern(glob string) *regexp.Regexp {
	said := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`).Replace(regexp.QuoteMeta(glob))
	said = braces.ReplaceAllStringFunc(said, func(list string) string {
		return "(?:" + strings.ReplaceAll(list[2:len(list)-2], ",", "|") + ")"
	})
	return regexp.MustCompile("^" + said + "$")
}

// entry is the list as an entry of the project's config.
func (l listed) entry(on bool) (wire.Entry, error) {
	e := wire.Entry{Key: listedPrefix + l.Name, On: on}
	if !on {
		return e, nil
	}
	options, err := json.Marshal(map[string][]string{"files": l.Files, "words": l.Words})
	if err != nil {
		return e, plugin.Bugf("the list does not marshal: %v", err)
	}
	e.Severity, e.Options = wire.SeverityError, options
	return e, nil
}
