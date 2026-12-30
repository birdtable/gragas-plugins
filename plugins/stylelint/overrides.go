package main

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// layer is what a built file, or one of its overrides, sets.
type layer struct {
	Files      []string                   `json:"files"`
	Rules      map[string]json.RawMessage `json:"rules"`
	Directives json.RawMessage            `json:"reportDescriptionlessDisables"`
}

// builtLayers is what a built file sets for every file, and its overrides in their order. A config that is no built file
// has none. The print of one probe holds only the overrides whose files the probe is among, so these are read from the
// file, which build writes as JSON.
func builtLayers(name, text string) (every layer, overrides []layer, err error) {
	if !isBuilt(name, text) {
		return layer{}, nil, nil
	}
	var file struct {
		layer
		Overrides []layer `json:"overrides"`
	}
	if err := json.Unmarshal([]byte(builtShape.FindStringSubmatch(text)[1]), &file); err != nil {
		return layer{}, nil, plugin.Unreadablef("/config", "the overrides of %s cannot be read: %v", name, err)
	}
	for _, o := range file.Overrides {
		if len(o.Files) == 0 {
			return layer{}, nil, plugin.Unreadablef("/config", "an override of %s names no files", name)
		}
	}
	return file.layer, file.Overrides, nil
}

// readEntries is one entry for each rule that is set, the parts of a shared setting apart, and one for the directives.
func readEntries(rules map[string]json.RawMessage, directive json.RawMessage, def string) ([]wire.Entry, error) {
	out := []wire.Entry{}
	for _, key := range slices.Sorted(maps.Keys(rules)) {
		e, err := entry(key, rules[key], def)
		if err != nil {
			return nil, err
		}
		parts, err := split(e)
		if err != nil {
			return nil, err
		}
		out = append(out, parts...)
	}
	if len(directive) > 0 {
		e, err := directiveEntry(directive, def)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, nil
}

// climbs reports whether a glob names a folder above the one it is read from.
func climbs(glob string) bool {
	return slices.Contains(strings.Split(glob, "/"), "..")
}

// readable is the globs as gragas reads them, which take no backslash, bracket or brace. A backslash before a character
// that is plain there is dropped; a glob that needs one, or holds a bracket or a brace, cannot be said.
func readable(globs []string) ([]string, bool) {
	out := make([]string, len(globs))
	for i, glob := range globs {
		var b strings.Builder
		escaped := false
		for _, c := range glob {
			switch {
			case escaped && !strings.ContainsRune("()!+@|", c), !escaped && strings.ContainsRune("[]{}", c):
				return nil, false
			case !escaped && c == '\\':
				escaped = true
				continue
			}
			escaped = false
			b.WriteRune(c)
		}
		if escaped {
			return nil, false
		}
		out[i] = b.String()
	}
	return out, true
}

// mostFiles is the most globs the contract lets an exception name.
const mostFiles = 1024

// mostExcepts is the most exceptions the contract lets an entry hold.
const mostExcepts = 1024

// excepted adds to each entry an override sets how it stands in that override's files, in the file's order. An override
// takes the place of a rule's whole setting, so a part of it that the override does not hold is off there. An entry that
// nothing sets for every file is off outside its exceptions.
// An exception's files are read from the folder of the config, as the file has them.
func excepted(every []wire.Entry, overrides []layer, def string) ([]wire.Entry, error) {
	if len(overrides) == 0 {
		for i := range every {
			every[i].Except = []wire.Except{}
		}
		return every, nil
	}
	byKey := map[string]*wire.Entry{}
	add := func(e wire.Entry) *wire.Entry {
		e.Except = []wire.Except{}
		byKey[e.Key] = &e
		return &e
	}
	for _, e := range every {
		add(e)
	}
	for _, o := range overrides {
		there, err := readEntries(o.Rules, o.Directives, def)
		if err != nil {
			return nil, err
		}
		set := map[string]wire.Entry{}
		for _, e := range there {
			set[e.Key] = e
		}
		for key := range byKey {
			rule, _, _ := strings.Cut(key, ":")
			if _, ok := o.Rules[rule]; ok {
				if _, held := set[key]; !held {
					set[key] = wire.Entry{Key: key}
				}
			}
		}
		// a glob that climbs out of the config's folder takes no file below it
		files := slices.DeleteFunc(slices.Clone(o.Files), climbs)
		said, sayable := readable(files)
		for _, key := range slices.Sorted(maps.Keys(set)) {
			e, ok := byKey[key]
			if !ok {
				e = add(wire.Entry{Key: key})
			}
			s := set[key]
			if len(files) == 0 {
				continue
			}
			if !sayable || len(said) > mostFiles {
				e.Except = append(e.Except, wire.Except{Partial: true, At: "overrides"})
				continue
			}
			// an exception that says no options is read with the entry's own
			if s.On && s.Options == nil && e.Options != nil {
				s.Options = wire.Value("{}")
			}
			e.Except = append(e.Except, wire.Except{Files: said, On: &s.On, Severity: s.Severity, Value: s.Value, Options: s.Options})
		}
	}
	out := []wire.Entry{}
	for _, key := range slices.Sorted(maps.Keys(byKey)) {
		e := *byKey[key]
		if len(e.Except) > mostExcepts {
			e.Except = []wire.Except{{Partial: true, At: "overrides"}}
		}
		out = append(out, e)
	}
	return out, nil
}

// everyRead is the overrides with each glob that cannot be said replaced, so that what is known to be set for some
// files is read as that, whichever files they are.
func everyRead(overrides []layer) []layer {
	out := slices.Clone(overrides)
	for i, o := range out {
		files := slices.DeleteFunc(slices.Clone(o.Files), climbs)
		if _, ok := readable(files); !ok || len(files) > mostFiles {
			out[i].Files = []string{"unread"}
		}
	}
	return out
}
