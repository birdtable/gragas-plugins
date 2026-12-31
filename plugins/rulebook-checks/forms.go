package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"fmt"
	"maps"
	"slices"
	"strings"
	"unicode"
)

// most names an object of places or made files holds, and most items a list or the groups of one place.
const (
	mostNames = 64
	mostItems = 128
)

// forms are the options the runner takes out of an entry and reads itself, each with why a value is not of its form,
// "" for one that is. A wrong one would end the whole run of the checks, so the build refuses it.
var forms = map[string]func(jsontext.Value) string{
	"places":  placesFault,
	"made":    madeFault,
	"made_by": madeByFault,
	"one":     oneFault,
}

// placesFault holds what the runner's placesFault holds: by name a text, a list of texts, or such a list for each
// group.
func placesFault(v jsontext.Value) string {
	places, ok := object(v)
	if !ok || len(places) > mostNames {
		return "it is an object of at most 64 names"
	}
	for _, name := range slices.Sorted(maps.Keys(places)) {
		place := places[name]
		if isText(place) || isTexts(place, mostItems) {
			continue
		}
		groups, ok := object(place)
		if !ok || len(groups) == 0 || len(groups) > mostItems {
			return fmt.Sprintf("the place %q: it is a text, a list of texts, or such a list for each group", name)
		}
		for _, group := range slices.Sorted(maps.Keys(groups)) {
			if !isTexts(groups[group], mostItems) {
				return fmt.Sprintf("the place %q: its group %q is a list of 1 to 128 texts", name, group)
			}
		}
	}
	return ""
}

// madeFault holds made to one path inside the project for each name, a folder's ending in "/".
func madeFault(v jsontext.Value) string {
	made, ok := object(v)
	if !ok || len(made) > mostNames {
		return "it is an object of at most 64 names"
	}
	for _, name := range slices.Sorted(maps.Keys(made)) {
		var path string
		if json.Unmarshal(made[name], &path) != nil || !inProject(strings.TrimSuffix(path, "/")) {
			return fmt.Sprintf("%q: it is a path inside the project, a folder's ending in /", name)
		}
	}
	return ""
}

// inProject is the runner's inside: a path that stays inside its folder, in the one spelling git uses.
func inProject(path string) bool {
	if strings.ContainsAny(path, `\:`) || strings.ContainsFunc(path, unicode.IsControl) {
		return false
	}
	return !slices.ContainsFunc(strings.Split(path, "/"), func(part string) bool {
		return part == "" || part == "." || part == ".." || strings.EqualFold(part, ".git")
	})
}

func madeByFault(v jsontext.Value) string {
	if !isText(v) {
		return "it is one text"
	}
	return ""
}

func oneFault(v jsontext.Value) string {
	if !isTexts(v, mostNames) {
		return "it is a list of 1 to 64 place names"
	}
	return ""
}

// unplaced is why one names what places does not hold, "" where each of its names is a place: nothing would hold such a
// name to one path. Both are of their forms here.
func unplaced(options map[string]jsontext.Value) string {
	var names []string
	if v, ok := options["one"]; !ok || json.Unmarshal(v, &names) != nil {
		return ""
	}
	places, _ := object(options["places"])
	for _, name := range names {
		if _, ok := places[name]; !ok {
			return fmt.Sprintf("%q is no name of places", name)
		}
	}
	return ""
}

func object(v jsontext.Value) (map[string]jsontext.Value, bool) {
	var m map[string]jsontext.Value
	if v.Kind() != '{' || json.Unmarshal(v, &m) != nil {
		return nil, false
	}
	return m, true
}

func isText(v jsontext.Value) bool {
	var s string
	return json.Unmarshal(v, &s) == nil && s != ""
}

func isTexts(v jsontext.Value, most int) bool {
	var list []jsontext.Value
	if json.Unmarshal(v, &list) != nil || len(list) == 0 || len(list) > most {
		return false
	}
	return !slices.ContainsFunc(list, func(item jsontext.Value) bool { return !isText(item) })
}
