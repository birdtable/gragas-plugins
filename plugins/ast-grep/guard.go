package main

import (
	"errors"
	"io"
	"path"
	"strings"

	"go.yaml.in/yaml/v3"
)

// manifest.json states config_loads_code false, and the refusals merger.Plan makes with these are what that rests on:
// ast-grep loads a native library for each language a sgconfig.yml's customLanguages names.

// isProjectConfig is whether ast-grep reads a file of this name as its project config. Case is folded, since a file
// system may not tell cases apart.
func isProjectConfig(f string) bool {
	base := path.Base(f)
	return strings.EqualFold(base, "sgconfig.yml") || strings.EqualFold(base, "sgconfig.yaml")
}

// namesCustomLanguages is whether a document of the text holds customLanguages at its top, by a merge key too. It
// errs on a document it cannot read as a mapping.
func namesCustomLanguages(text string) (bool, error) {
	dec := yaml.NewDecoder(strings.NewReader(text))
	for {
		var doc map[any]any
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			return false, nil
		} else if err != nil {
			return false, err
		}
		if holdsCustomLanguages(doc) {
			return true, nil
		}
	}
}

func holdsCustomLanguages(doc map[any]any) bool {
	for k := range doc {
		if s, ok := k.(string); ok && strings.EqualFold(s, "customLanguages") {
			return true
		}
	}
	return false
}

// loadsNoCode is namesCustomLanguages' reading of one document already parsed: an error for one that names
// customLanguages, or that does not decode to a mapping.
func loadsNoCode(n *yaml.Node) error {
	var doc map[any]any
	if err := n.Decode(&doc); err != nil {
		return err
	}
	if holdsCustomLanguages(doc) {
		return errors.New("customLanguages")
	}
	return nil
}
