package main

import (
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Preset writes an empty syncpackrc.json: every status code is on by itself at syncpack's default severity, and
// syncpack has no switch for one code. An entry that asks for anything else is refused.
func (Syncpack) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		switch {
		case !slices.Contains(codes, e.Key):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no status code of syncpack", e.Key)
		case given(e.Options):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "syncpack has no options for a status code, and the plugin writes none of %s", e.Key)
		case given(e.Value):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "syncpack has no value for a status code, and the plugin writes none of %s", e.Key)
		case e.Off:
			return wire.PresetResponse{}, plugin.Refusedf(at, "syncpack cannot switch the status code %s off", e.Key)
		case e.Severity != (settings{}).severity(e.Key):
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "syncpack ranks a status code only inside a version group, so the preset holds %s at syncpack's own %s, not %q", e.Key, settings{}.severity(e.Key), e.Severity)
		}
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: "{}\n"}}}, nil
}

// Merge merges the project's own file into the preset (the SDK's merge: objects member by member, the project winning,
// a list the project writes its own whole). The project's file is held to the same allowlist as a config.
func (Syncpack) Merge(req wire.MergeRequest) (wire.MergeResponse, error) {
	// The engine sends the project's file at the path of merge.file; one at another path was never the project's.
	for i, f := range req.Project {
		if f.Path != presetName {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/project/%d", i), "the project's file is sent at %s, the path of the merge's file, not at %s", presetName, f.Path)
		}
	}
	resp, err := new(declarative.Plugin).Merge(req)
	if err != nil {
		return resp, err
	}
	for i, f := range req.Project {
		if _, err := read(fmt.Sprintf("/project/%d/data/text", i), f.Path, f.Data.Data); err != nil {
			return wire.MergeResponse{}, err
		}
	}
	return resp, nil
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}
