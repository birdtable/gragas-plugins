package main

import (
	"regexp"
	"slices"
	"strings"
)

// behind.go is what compare knows of a config beyond its own text. A package or a module it takes from may set a rule
// otherwise for some files, which no print of one file shows. The placed built file's text is our own.

const placedText = `["'][^"'\n\r]*` + `\.gragas/presets/stylelint/[^"'\n\r]*["']`

var (
	// extendsPlaced is an `extends` of placed files alone, written out, with nothing done to it.
	extendsPlaced = regexp.MustCompile(`\bextends["']?\s*:\s*(?:` + placedText + `|\[\s*(?:` + placedText + `\s*,?\s*)*\])\s*[,}]`)
	takes         = regexp.MustCompile(`\b(?:import|require|from|extends)\b`)
)

// goesBeyond says whether a config takes from anything but the placed built file.
func goesBeyond(name, text string) bool {
	if javascript(name) {
		return takes.MatchString(code(extendsPlaced.ReplaceAllString(text, "")))
	}
	doc, ok := readDoc(text)
	return !ok || othersUnder(doc["extends"])
}

func othersUnder(value any) bool {
	switch t := value.(type) {
	case nil:
		return false
	case string:
		return !strings.Contains(t, presetsDir+"/")
	case []any:
		return slices.ContainsFunc(t, othersUnder)
	case map[string]any:
		return othersUnder(t["extends"])
	}
	return true
}
