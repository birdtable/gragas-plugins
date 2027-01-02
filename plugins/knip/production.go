package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// productionKey is the one line of project.json that is not knip's: it asks for a second run in production mode. knip
// refuses a key it does not know, so it is taken out before the file is held to the allowlist and merged.
const productionKey = "production"

// asksProduction is the project's own file without that line, and what the line says. A file without the line is
// returned as it came, as is one that is not an object, which the reading after this refuses.
func asksProduction(data []byte) ([]byte, bool, error) {
	root, err := object(data)
	if err != nil {
		return data, false, nil
	}
	value, there := root[productionKey]
	if !there {
		return data, false, nil
	}
	production, ok := value.(bool)
	if !ok {
		return nil, false, fmt.Errorf("%q is true or false", productionKey)
	}
	delete(root, productionKey)
	rest, err := json.Marshal(root)
	return rest, production, err
}

// unmarked is why production mode would not read what a config writes, "" when it would. knip takes an entry or project
// pattern without a trailing ! out of that mode, so each key the root or a workspace writes needs one with it. A key
// that is not written has knip's own patterns, which are marked.
func unmarked(data []byte) string {
	root, err := object(data)
	if err != nil {
		return "the config is not one JSON object"
	}
	scopes, names := map[string]map[string]any{"": root}, []string{""}
	workspaces, _ := root["workspaces"].(map[string]any)
	for _, name := range sortedKeys(workspaces) {
		if w, ok := workspaces[name].(map[string]any); ok {
			at := "workspaces." + name + "."
			scopes[at], names = w, append(names, at)
		}
	}
	marked := func(p string) bool { return strings.HasSuffix(p, "!") && !strings.HasPrefix(p, "!") }
	for _, at := range names {
		for _, key := range []string{"entry", "project"} {
			if v, written := scopes[at][key]; written && !slices.ContainsFunc(texts(v), marked) {
				return "production mode reads only the patterns that end in !, and " + strconv.Quote(at+key) + " has none"
			}
		}
	}
	return ""
}
