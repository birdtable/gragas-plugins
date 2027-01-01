package main

import (
	_ "embed"
	"encoding/json"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	scriptName = "run.mjs"
	// head is the first line of the built script, and says all it was built from.
	head = "// The publint rules of this project: "
)

//go:embed body.mjs
var body string

// built is what the script is built from: each entry's level, and the folders whose package a decision leaves out.
type built struct {
	Rules   map[string]string `json:"rules"`
	LeftOut []string          `json:"left_out"`
}

// script is the built file. A map encodes with its keys in order, so one set of rules has one text.
func script(b built) string {
	if b.Rules == nil {
		b.Rules = map[string]string{}
	}
	b.LeftOut = append([]string{}, b.LeftOut...)
	// Neither can fail: strings and lists of them.
	all, _ := json.Marshal(b)
	rules, _ := json.Marshal(b.Rules)
	left, _ := json.Marshal(b.LeftOut)
	return head + string(all) + "\nconst RULES = " + string(rules) + "\nconst LEFT_OUT = " + string(left) + "\n" + body
}

// scriptBuilt is what a script was built from, read only where it is the one build writes: an edited script may check
// nothing at all.
func scriptBuilt(at, path, text string) (built, error) {
	line, _, _ := strings.Cut(text, "\n")
	said, ok := strings.CutPrefix(line, head)
	var out built
	if ok {
		ok = json.Unmarshal([]byte(said), &out) == nil
	}
	for _, key := range slices.Sorted(maps.Keys(out.Rules)) {
		ok = ok && known(key) && level(out.Rules[key])
	}
	if !ok || text != script(out) {
		return built{}, plugin.Unreadablef(at, "%s is not the script build writes", path)
	}
	return out, nil
}

func known(key string) bool { return key == targetsKey || slices.Contains(codes, key) }

func level(said string) bool {
	return said == "off" || said == string(wire.SeverityError) || said == string(wire.SeverityWarning)
}
