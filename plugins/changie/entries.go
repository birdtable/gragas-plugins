package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"path"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Plan runs no changie: its one round reads each config. A config that does not parse, and a built file that is not one,
// are refused here.
func (Changie) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.For != wire.ForConfig {
		return wire.PlanResponse{}, plugin.Unsupportedf("no run of changie is judged: the plan is for the config alone")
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
		_, _, err := built(data)
		return err
	}
	_, _, err := parse(data)
	return err
}

// parse is the unreleasedDir of a config, "" where it has none, and its document for the lines of what it holds. The
// error is one line.
func parse(data []byte) (string, *yaml.Node, error) {
	var doc yaml.Node
	var c struct {
		Dir string `yaml:"unreleasedDir"`
	}
	if err := errors.Join(yaml.Unmarshal(data, &doc), yaml.Unmarshal(data, &c)); err != nil {
		// A type error says what is wrong on the lines under its first.
		why, _, _ := strings.Cut(err.Error(), "\n")
		if wrong, ok := errors.AsType[*yaml.TypeError](err); ok && len(wrong.Errors) > 0 {
			why = wrong.Errors[0]
		}
		return "", nil, errors.New(why)
	}
	return c.Dir, &doc, nil
}

// clean is a folder's name in one spelling. An empty one stays empty, which path.Clean would make ".".
func clean(dir string) string {
	if dir == "" {
		return ""
	}
	return path.Clean(dir)
}

// Entries are the one key of a config: of the project's config the folder it names, "" where it names none; of the built
// file the folder the rules ask, and no entry where it names none. A config that can't be read is unreadable.
func (Changie) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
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
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", "there is no one changie config to read: %d were given", len(files))
	}
	var dir string
	var named bool
	var err error
	if path.Base(files[0].Path) == builtName {
		dir, named, err = built(files[0].Data.Raw())
	} else {
		dir, _, err = parse(files[0].Data.Raw())
		named = true
	}
	if err != nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", "%s: %v", files[0].Path, err)
	}
	if !named {
		return wire.EntriesResponse{Entries: []wire.Entry{}}, nil
	}
	v, err := json.Marshal(clean(dir))
	if err != nil {
		return wire.EntriesResponse{}, plugin.Bugf("the value of %s did not encode: %v", dirKey, err)
	}
	return wire.EntriesResponse{Entries: []wire.Entry{{Key: dirKey, On: true, Value: v}}}, nil
}

// built is the folder a built file names, and whether it names one: comment lines, then one JSON object.
func built(data []byte) (dir string, named bool, err error) {
	text := string(data)
	for strings.HasPrefix(text, "#") {
		_, text, _ = strings.Cut(text, "\n")
	}
	var object map[string]any
	if json.Unmarshal([]byte(text), &object) != nil || object == nil {
		return "", false, errors.New("not the file the plugin builds: after its comment there is no JSON object")
	}
	for key, v := range object {
		s, ok := v.(string)
		if key != dirKey || !ok || s == "" {
			return "", false, fmt.Errorf("not the file the plugin builds: %q is no folder of %s", key, dirKey)
		}
		dir, named = s, true
	}
	return dir, named, nil
}
