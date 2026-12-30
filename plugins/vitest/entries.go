package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Plan runs no Vitest: its one round reads each config. A config whose text does not split into tokens or pair its
// brackets, and a built file that is not one, are refused here.
func (Vitest) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.For != wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("no run of Vitest is judged: the plan is for the config alone")
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	steps := []wire.Step{}
	for i, c := range req.Config {
		if err := plugin.RefuseUnsafePath(i, c.Path); err != nil {
			return wire.PlanResponse{}, err
		}
		if c.Data != nil {
			if err := readable(c.Path, string(c.Data.Raw())); err != nil {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%v", err)
			}
			// a read of the built file would give the project's file of that name in its place
			if path.Base(c.Path) == builtName {
				continue
			}
		}
		steps = append(steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
	}
	return wire.PlanResponse{Final: true, Steps: steps}, nil
}

// readable is why the file cannot be read at all, or nil. A config that splits and pairs but holds what can't be
// seen whole passes here, and Entries says what was not seen.
func readable(name, text string) error {
	if path.Base(name) == builtName {
		_, err := built(text)
		return err
	}
	if _, err := config(text); errors.As(err, &refused{}) {
		return err
	}
	return nil
}

// Entries are the settings a config gives its test object. Of the project's config they are all three, one it does not
// name at Vitest's default; of the built file, those it names, which are what the rules ask. A value that can't be
// known makes the config unreadable, never a guess.
func (Vitest) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	// gragas leaves a file the plan's read returned out of the config, so both hold files
	files := []wire.File{}
	for _, c := range req.Config {
		if c.Data != nil {
			files = append(files, wire.File{Path: c.Path, Data: *c.Data})
		}
	}
	for _, r := range req.Have {
		if r.Kind == wire.KindRead {
			files = append(files, r.Files...)
		}
	}
	unreadable := func(format string, a ...any) (wire.EntriesResponse, error) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", format, a...)
	}
	var values map[string]any
	if len(files) == 1 && path.Base(files[0].Path) == builtName {
		v, err := built(string(files[0].Data.Raw()))
		if err != nil {
			return unreadable("%s: %v", files[0].Path, err)
		}
		values = v
	} else {
		read, unseen := counted(files)
		switch {
		case len(unseen) > 0:
			return unreadable("%s: %s", unseen[0].File, unseen[0].Why)
		case len(read) != 1:
			return unreadable("there is no one Vitest config to read: %d were given", len(read))
		}
		v, err := settings(string(read[0].Data.Raw()))
		if err != nil {
			return unreadable("%s: %v", read[0].Path, err)
		}
		values = v
	}
	out := []wire.Entry{}
	for _, key := range slices.Sorted(maps.Keys(values)) {
		v, err := json.Marshal(values[key])
		if err != nil {
			return wire.EntriesResponse{}, plugin.Bugf("the value of %s did not encode: %v", key, err)
		}
		out = append(out, wire.Entry{Key: key, On: true, Value: v})
	}
	return wire.EntriesResponse{Entries: out}, nil
}

// settings is every setting as the project's config leaves it.
func settings(text string) (map[string]any, error) {
	root, err := config(text)
	if err != nil {
		return nil, err
	}
	test, known, err := found(root, "test")
	switch {
	case err != nil:
		return nil, err
	case !known:
		return nil, errors.New("what test holds is not known")
	case test != nil && !test.object():
		return nil, fmt.Errorf("line %d: test is not an object literal", test.line)
	}
	if test != nil {
		for _, name := range []string{"projects", "workspace"} {
			v, _, err := found(*test, name)
			if err != nil {
				return nil, err
			}
			if v != nil {
				return nil, fmt.Errorf("line %d: test.%s sets settings of its own, which are not read", v.line, name)
			}
		}
	}
	out := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(defaults)) {
		v, _, err := at(root, test, key)
		if err != nil {
			return nil, err
		}
		if v == nil {
			return nil, fmt.Errorf("what test.%s holds is not known", key)
		}
		out[key] = v
	}
	return out, nil
}

// built is the settings a built file names: comment lines, then one JSON object of test.<setting> to its value.
func built(text string) (map[string]any, error) {
	for strings.HasPrefix(text, "#") {
		_, text, _ = strings.Cut(text, "\n")
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(text), &object); err != nil || object == nil {
		return nil, errors.New("not the file the plugin builds: after its comment there is no JSON object")
	}
	out := map[string]any{}
	for _, name := range slices.Sorted(maps.Keys(object)) {
		key, under := strings.CutPrefix(name, "test.")
		if _, ok := defaults[key]; !under || !ok {
			return nil, fmt.Errorf("not the file the plugin builds: %q is no setting of the plugin's", name)
		}
		if !fits(key, object[name]) {
			return nil, fmt.Errorf("not the file the plugin builds: %s has a value of another kind", name)
		}
		out[key] = object[name]
	}
	return out, nil
}

// fits is whether v is of the kind the setting takes: a provider's name, else true or false.
func fits(key string, v any) bool {
	if key == providerKey {
		name, _ := v.(string)
		return name != ""
	}
	_, ok := v.(bool)
	return ok
}
