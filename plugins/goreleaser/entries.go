package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Plan runs no GoReleaser: its one round reads each config. A config that does not parse, and a built file that is not
// one, are refused here.
func (Goreleaser) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.For != wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("no run of goreleaser is judged: the plan is for the config alone")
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
			if err := readable(c.Path, c.Data.Raw()); err != nil {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%v", err)
			}
			// a read of the built file would give a file of the project's of that name in its place
			if path.Base(c.Path) == builtName {
				continue
			}
		}
		steps = append(steps, wire.Step{Read: &wire.Read{Glob: c.Path}})
	}
	return wire.PlanResponse{Final: true, Steps: steps}, nil
}

// readable is why the file cannot be read at all, or nil.
func readable(name string, data []byte) error {
	if path.Base(name) == builtName {
		_, err := built(data)
		return err
	}
	_, _, err := parse(data)
	return err
}

// parse is the config of a file, and the root of its document for the lines of what it holds. The error is one line.
func parse(data []byte) (config, *yaml.Node, error) {
	var c config
	var doc yaml.Node
	if err := errors.Join(yaml.Unmarshal(data, &c), yaml.Unmarshal(data, &doc)); err != nil {
		// A type error says what is wrong on the lines under its first.
		why, _, _ := strings.Cut(err.Error(), "\n")
		if wrong, ok := errors.AsType[*yaml.TypeError](err); ok && len(wrong.Errors) > 0 {
			why = wrong.Errors[0]
		}
		return config{}, nil, errors.New(why)
	}
	if len(doc.Content) == 0 {
		return c, nil, nil
	}
	return c, doc.Content[0], nil
}

// Entries are the two keys of a config. Of the project's config, archives is which of the notice files every archive
// holds, and changelog.disable is what GoReleaser makes of it, false where the config does not name it. Of the built
// file, they are those it names, which are what the rules ask. What can't be known makes the config unreadable, never a
// guess.
func (Goreleaser) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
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
	if len(files) != 1 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", "there is no one GoReleaser config to read: %d were given", len(files))
	}
	read := settings
	if path.Base(files[0].Path) == builtName {
		read = built
	}
	values, err := read(files[0].Data.Raw())
	if err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", "%s: %v", files[0].Path, err)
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

// settings is the two keys as the project's config leaves them.
func settings(data []byte) (map[string]any, error) {
	c, _, err := parse(data)
	if err != nil {
		return nil, err
	}
	if len(c.Includes) > 0 {
		return nil, errors.New(included)
	}
	disable := false
	switch v := c.Changelog.Disable.(type) {
	case nil:
	case bool:
		disable = v
	case string:
		if strings.Contains(v, "{{") {
			return nil, errors.New("changelog.disable is a template, which can answer either way")
		}
		disable = strings.ToLower(strings.TrimSpace(v)) == "true"
	default:
		return nil, errors.New("changelog.disable is neither true or false nor text")
	}
	archives := c.Archives
	if len(archives) == 0 {
		archives = []archive{{}}
	}
	lacked, unsure, pattern := map[string]bool{}, map[string]bool{}, ""
	for _, a := range archives {
		if a.Meta {
			continue
		}
		missing, open, unread := a.lacks(noticeFiles())
		// a platform that ships as the bare binary ships none of the files
		if slices.ContainsFunc(a.Overrides, func(o override) bool { return isBinary(o.Format, o.Formats) }) {
			missing = noticeFiles()
		}
		for _, f := range missing {
			lacked[f] = true
		}
		for _, f := range open {
			unsure[f] = true
		}
		if pattern == "" {
			pattern = unread
		}
	}
	held := []string{}
	for _, f := range noticeFiles() {
		switch {
		case lacked[f]:
		case unsure[f]:
			return nil, fmt.Errorf("this plugin does not read the pattern %q, so whether every archive holds %s is not told", pattern, f)
		default:
			held = append(held, f)
		}
	}
	return map[string]any{archivesKey: held, changelogKey: disable}, nil
}

// built is the keys a built file names: comment lines, then one JSON object of each key to its value.
func built(data []byte) (map[string]any, error) {
	text := string(data)
	for strings.HasPrefix(text, "#") {
		_, text, _ = strings.Cut(text, "\n")
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal([]byte(text), &object); err != nil || object == nil {
		return nil, errors.New("not the file the plugin builds: after its comment there is no JSON object")
	}
	out := map[string]any{}
	for _, key := range slices.Sorted(maps.Keys(object)) {
		switch key {
		case archivesKey:
			var files []string
			if json.Unmarshal(object[key], &files) != nil || !slices.Equal(files, noticeFiles()) {
				return nil, fmt.Errorf("not the file the plugin builds: %s has another value", key)
			}
			out[key] = files
		case changelogKey:
			var disable bool
			if json.Unmarshal(object[key], &disable) != nil {
				return nil, fmt.Errorf("not the file the plugin builds: %s is neither true nor false", key)
			}
			out[key] = disable
		default:
			return nil, fmt.Errorf("not the file the plugin builds: %q is no key of the plugin's", key)
		}
	}
	return out, nil
}
