package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// An entry may carry its Vale rule in its options, and the build writes it to the rule's style file beside the built
// file. Only a kind of rule that is data is taken, and of it only the keys that kind reads: no script, no word list,
// model or other file named by path, no action, and no other rule's definition.

// vocabStyle is the folder of StylesPath that Vale reads as its own: vocabularies and what rules load by name.
const vocabStyle = "config"

var commonKeys = []string{"extends", "message", "level", "description", "link", "limit", "scope"}

// kindKeys are the keys of each kind of rule beside commonKeys. A kind not named here is refused.
var kindKeys = map[string][]string{
	"existence":      {"tokens", "raw", "exceptions", "append", "ignorecase", "nonword", "vocab"},
	"substitution":   {"swap", "exceptions", "ignorecase", "nonword", "vocab", "capitalize", "matchcase", "pos"},
	"occurrence":     {"token", "max", "min", "ignorecase"},
	"repetition":     {"tokens", "max", "ignorecase", "alpha", "vocab", "exceptions"},
	"consistency":    {"either", "nonword", "ignorecase", "options", "first", "prefer", "as"},
	"conditional":    {"first", "second", "exceptions", "ignorecase", "vocab"},
	"capitalization": {"match", "style", "exceptions", "indicators", "threshold", "vocab", "prefix"},
	"sequence":       {"tokens", "exceptions", "ignorecase"},
	"readability":    {"metrics", "grade"},
}

// ruleText is the style file's text without the mark: the options of e as JSON, which Vale reads as YAML, with its
// keys in order. It refuses options that are no rule of data.
func ruleText(at string, e wire.BuildEntry) (string, error) {
	at += "/options"
	style, _, _ := strings.Cut(e.Key, ".")
	if strings.EqualFold(style, builtin) || strings.EqualFold(style, vocabStyle) {
		return "", plugin.Refusedf(at, "%s: the style %s is Vale's own, and the plugin writes no rule file in it", e.Key, style)
	}
	var rule map[string]any
	d := json.NewDecoder(bytes.NewReader(e.Options))
	d.UseNumber()
	if err := d.Decode(&rule); err != nil || rule == nil {
		return "", plugin.Refusedf(at, "the options of %s are its Vale rule, an object", e.Key)
	}
	kind, _ := rule["extends"].(string)
	keys, ok := kindKeys[kind]
	if !ok {
		return "", plugin.Refusedf(at+"/extends", "%s extends %q, and the plugin writes a rule that extends one of %s",
			e.Key, kind, strings.Join(slices.Sorted(maps.Keys(kindKeys)), ", "))
	}
	// Vale reads a key in any case, so only the exact name is taken.
	for _, key := range slices.Sorted(maps.Keys(rule)) {
		if !slices.Contains(commonKeys, key) && !slices.Contains(keys, key) {
			return "", plugin.Refusedf(at, "%s: the plugin writes no key %q of a rule that extends %s", e.Key, key, kind)
		}
		if rule[key] == nil {
			return "", plugin.Refusedf(at, "%s: the key %q has no value", e.Key, key)
		}
	}
	if m, _ := rule["message"].(string); m == "" {
		return "", plugin.Refusedf(at+"/message", "%s has no message", e.Key)
	}
	if level, ok := rule["level"]; ok && level != "suggestion" && level != lineWarning && level != lineError {
		return "", plugin.Refusedf(at+"/level", "%s: a level is suggestion, warning or error", e.Key)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(rule); err != nil {
		return "", err
	}
	return escaped(b.String()), nil
}

// escaped writes as \uXXXX each character JSON leaves as it is and YAML reads otherwise: it folds U+0085 to a space
// and refuses the others. JSON holds them inside quotes alone, where YAML reads the escape.
func escaped(text string) string {
	var b strings.Builder
	for _, r := range text {
		if r >= 0x7f && r <= 0x9f || r == 0xfffe || r == 0xffff {
			fmt.Fprintf(&b, `\u%04x`, r)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// styleFiles are the rules the entries carry, by key.
type styleFiles map[string]string

// add takes the rule of e, and refuses one that would share a file, or a style's folder, with another.
func (s styleFiles) add(at string, e wire.BuildEntry) error {
	if !plugin.Given(e.Options) {
		return nil
	}
	text, err := ruleText(at, e)
	if err != nil {
		return err
	}
	style, _, _ := strings.Cut(e.Key, ".")
	for _, key := range slices.Sorted(maps.Keys(s)) {
		other, _, _ := strings.Cut(key, ".")
		if strings.EqualFold(style, other) && style != other || strings.EqualFold(e.Key, key) && e.Key != key {
			return plugin.Refusedf(at+"/key", "%s and %s differ by case alone, and would share a file on some machines", e.Key, key)
		}
	}
	if prior, ok := s[e.Key]; ok && prior != text {
		return plugin.Refusedf(at+"/options", "two entries of %s differ in their rule, and the plugin writes one file", e.Key)
	}
	s[e.Key] = text
	return nil
}

// files are the style files of the rules that lines turn on.
func (s styleFiles) files(mark string, lines map[string]string) []wire.BuiltFile {
	out := []wire.BuiltFile{}
	for _, key := range slices.Sorted(maps.Keys(s)) {
		if line, ok := lines[key]; !ok || line == lineOff {
			continue
		}
		style, rule, _ := strings.Cut(key, ".")
		out = append(out, wire.BuiltFile{Path: builtStyles + "/" + style + "/" + rule + ".yml", Text: "# " + mark + "\n" + s[key], Role: wire.RoleBuilt})
	}
	return out
}
