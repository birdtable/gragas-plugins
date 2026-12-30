package main

import (
	"path"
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
	placedPaths   = regexp.MustCompile(placedText)
	takes         = regexp.MustCompile(`\b(?:import|require|from|extends)\b`)
)

// goesBeyond says whether a config takes from anything but the placed built file.
func goesBeyond(name, text string) bool {
	elsewhere := func(quoted string) bool { return !placedFrom(name, quoted[1:len(quoted)-1]) }
	if javascript(name) {
		return takes.MatchString(code(extendsPlaced.ReplaceAllStringFunc(text, func(extends string) string {
			if slices.ContainsFunc(placedPaths.FindAllString(extends, -1), elsewhere) {
				return extends
			}
			return ""
		})))
	}
	doc, ok := readDoc(text)
	return !ok || othersUnder(name, doc["extends"])
}

// placedFrom says whether what the config named name takes as from is a placed file of this project: its whole path
// from the project's folder, so another project's is not.
func placedFrom(name, from string) bool {
	return strings.HasPrefix(from, ".") && strings.HasPrefix(path.Join(path.Dir(name), from), presetsDir+"/")
}

func othersUnder(name string, value any) bool {
	switch t := value.(type) {
	case nil:
		return false
	case string:
		return !placedFrom(name, t)
	case []any:
		return slices.ContainsFunc(t, func(one any) bool { return othersUnder(name, one) })
	case map[string]any:
		return othersUnder(name, t["extends"])
	}
	return true
}
