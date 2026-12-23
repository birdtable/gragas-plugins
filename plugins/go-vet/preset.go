package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"golang.org/x/mod/module"
)

// placed is the one file of the preset, and placedAt is where the engine places it in a project.
const (
	placed   = "go-analyzers.json"
	placedAt = ".gragas/presets/go/" + placed
)

// analyzers is go-analyzers.json: the tool line of the build that runs, "" for the only one, and the flags handed to
// it, each by the name `go vet` takes it by, <analyzer>.<flag>.
type analyzers struct {
	Build string            `json:"build,omitempty"`
	Flags map[string]string `json:"flags"`
}

// entryOptions is what an entry's options may hold.
type entryOptions struct {
	Build string                     `json:"build"`
	Flags map[string]json.RawMessage `json:"flags"`
}

// word is an analyzer's or a flag's name. It holds no dot, no `=` and no space, so a flag's name reads one way.
var word = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// Preset writes go-analyzers.json from the entries: the build their options name, which is one for all of them, and
// their flags. An analyzer is code and is on by being in the build, so an entry with no options writes nothing.
func (GoVet) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	out := analyzers{Flags: map[string]string{}}
	for i, e := range req.Entries {
		if err := out.take(e); err != nil {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d", i), "the entry of %q: %s", e.Key, err)
		}
	}
	text, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("%s does not write: %v", placed, err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: placed, Text: string(text) + "\n"}}}, nil
}

// take adds one entry's options to the file.
func (a *analyzers) take(e wire.PresetEntry) error {
	if v := strings.TrimSpace(string(e.Value)); v != "" && v != "null" {
		return fmt.Errorf("it has a value, which no flag takes: a flag is set by its options")
	}
	raw := strings.TrimSpace(string(e.Options))
	if raw == "" || raw == "null" {
		return nil
	}
	var o entryOptions
	if err := strict(raw, &o); err != nil {
		return fmt.Errorf("its options hold build and flags: %w", err)
	}
	if o.Build != "" {
		if err := module.CheckImportPath(o.Build); err != nil {
			return fmt.Errorf("build %q is not an import path", o.Build)
		}
		if a.Build != "" && a.Build != o.Build {
			return fmt.Errorf("build %q, and another entry names %q: one build runs", o.Build, a.Build)
		}
		a.Build = o.Build
	}
	for _, name := range slices.Sorted(maps.Keys(o.Flags)) {
		if !word.MatchString(e.Key) || !word.MatchString(name) {
			return fmt.Errorf("%q and %q do not make a flag's name", e.Key, name)
		}
		value, err := flagValue(o.Flags[name])
		if err != nil {
			return fmt.Errorf("the flag %s: %w", name, err)
		}
		full := e.Key + "." + name
		if was, twice := a.Flags[full]; twice && was != value {
			return fmt.Errorf("the flag %s is %q, and another entry says %q", name, value, was)
		}
		a.Flags[full] = value
	}
	return nil
}

// flagValue is a flag's value as the command line takes it: a string, a number or a boolean as it is, and a list of
// strings joined by commas, which none of them may hold.
func flagValue(raw json.RawMessage) (string, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	switch x := v.(type) {
	case string:
		return x, nil
	case bool:
		return strconv.FormatBool(x), nil
	case float64:
		return strings.TrimSpace(string(raw)), nil
	case []any:
		items := []string{}
		for _, item := range x {
			s, ok := item.(string)
			if !ok || s == "" || strings.Contains(s, ",") {
				return "", fmt.Errorf("a list holds words with no comma, not %v", item)
			}
			items = append(items, s)
		}
		return strings.Join(items, ","), nil
	}
	return "", fmt.Errorf("a value is a string, a number, a boolean or a list of words")
}

// strict reads one JSON value with no key that into does not have.
func strict(text string, into any) error {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return err
	}
	return ended(dec)
}

// ended is an error when anything but space follows what dec has read. More stops at a closing bracket, so it is asked
// for the next token instead.
func ended(dec *json.Decoder) error {
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return fmt.Errorf("more than one value")
	}
	return nil
}

// readPlaced is the project's placed file among what was gathered. A project with none, or with one that does not read,
// is refused: a run without the flags would hold no rule to what it asks, and must not come out clean.
func readPlaced(have []wire.Result) (analyzers, error) {
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if f.Path != placedAt {
				continue
			}
			a, err := parsePlaced(string(f.Data.Raw()))
			if err != nil {
				return a, plugin.Refusedf("/body/have", "%s does not read: %s", placedAt, firstLine(err.Error()))
			}
			return a, nil
		}
	}
	return analyzers{}, plugin.Refusedf("/body/have", "%s is not there, so the flags to run with are not known", placedAt)
}

// parsePlaced reads go-analyzers.json and nothing looser: the program that reads the same file holds the same rules, so
// the two cannot run with different flags. Go's decoder would take a key in another letter case, and the last of a key
// given twice.
func parsePlaced(text string) (analyzers, error) {
	a := analyzers{}
	dec := json.NewDecoder(strings.NewReader(text))
	err := object(dec, func(key string) error {
		switch key {
		case "build":
			return str(dec, &a.Build)
		case "flags":
			a.Flags = map[string]string{}
			return object(dec, func(name string) error {
				analyzer, flag, ok := strings.Cut(name, ".")
				if !ok || !word.MatchString(analyzer) || !word.MatchString(flag) {
					return fmt.Errorf("it holds %q, which is no <analyzer>.<flag>", name)
				}
				var value string
				if err := str(dec, &value); err != nil {
					return err
				}
				a.Flags[name] = value
				return nil
			})
		}
		return fmt.Errorf("it has no key %q: it holds build and flags", key)
	})
	if err != nil {
		return a, err
	}
	if a.Flags == nil {
		return a, fmt.Errorf("it has no flags key")
	}
	return a, ended(dec)
}

// object reads one JSON object, handing each key to member, which reads its value. A key given twice is refused.
func object(dec *json.Decoder, member func(string) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return fmt.Errorf("an object is wanted")
	}
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := t.(string)
		if seen[key] {
			return fmt.Errorf("the key %q is given twice", key)
		}
		seen[key] = true
		if err := member(key); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

// str reads one string: a null is none.
func str(dec *json.Decoder, into *string) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	s, ok := t.(string)
	if !ok {
		return fmt.Errorf("a string is wanted, not %v", t)
	}
	*into = s
	return nil
}

// words is the file's flags as go vet takes them, in one order.
func (a analyzers) words() []string {
	out := []string{}
	for _, name := range slices.Sorted(maps.Keys(a.Flags)) {
		out = append(out, "-"+name+"="+a.Flags[name])
	}
	return out
}
