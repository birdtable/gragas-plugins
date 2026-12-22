package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// mergeFile is the file of the merge, the manifest's merge.file and the adapter's preset path. The project's own lines
// are sent at this same path, not at the path of merge.project; a person edits them in project.json, and the engine
// sends that file under this name.
const mergeFile = "golangci.json"

// Merge is the SDK's merge, after the project's file is held to the path of the merge's file: the SDK would answer one
// at another path as a file of its own, and the preset alone as golangci.json. The SDK takes a list the project writes
// whole, so the lists are then joined, or the project's file is refused with what it would take out (lists.go). The
// project's file may not move where paths are read from, and the merged file may not hold two keys that are one to the
// tool.
func (p *plug) Merge(r wire.MergeRequest) (wire.MergeResponse, error) {
	for i, f := range r.Project {
		if f.Path != mergeFile {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/project/%d", i), "the project's file is sent at %s, the path of the merge's file, not at %s", mergeFile, f.Path)
		}
	}
	resp, err := p.Plugin.Merge(r)
	if err != nil || len(r.Project) == 0 {
		return resp, err
	}
	// The SDK has refused a second file of one path and one that is not JSON.
	theirs, err := document(r.Project[0].Data.Raw())
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	// Read as the tool reads it: a key written twice in two shapes or cases would not be the one the lists are held by.
	if _, _, err := settingsBlocks(theirs); err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	if movesPaths(theirs, "") {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%s is %s in the rulebook's file, so a path is read from the module's root: the project's file cannot say otherwise", pathModeKey, pathMode)
	}
	at := slices.IndexFunc(r.Preset, func(f wire.File) bool { return f.Path == mergeFile })
	to := slices.IndexFunc(resp.Files, func(f wire.PresetFile) bool { return f.Path == mergeFile })
	if at < 0 || to < 0 {
		return wire.MergeResponse{}, plugin.Refusedf("/preset", "the preset holds no %s", mergeFile)
	}
	preset, err := document(r.Preset[at].Data.Raw())
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/preset/%d", at), "%v", err)
	}
	merged, err := document([]byte(resp.Files[to].Text))
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	l := joinLists(preset, theirs, merged)
	if len(l.lost) > 0 {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "the project's file would take out of the rulebook's: %s. Turn a rule off by gragas's exemption or rung", strings.Join(l.lost, "; "))
	}
	if _, err := fold(merged); err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	if l.changed {
		var b bytes.Buffer
		writeJSON(&b, merged)
		resp.Files[to].Text = b.String() + "\n"
	}
	return resp, nil
}
