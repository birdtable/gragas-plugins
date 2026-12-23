package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// mergeFile is the file of the merge, the manifest's merge.file and the adapter's preset path. The project's own lines
// are sent at this same path, not at the path of merge.project; a person edits them in project.json, and the engine
// sends that file under this name.
const mergeFile = "golangci.yml"

// nextLine is U+0085, which JSON writes as it is and YAML reads there as a line break: golangci-lint would read
// another value than the one the merge holds, so a file that holds it is not laid.
const (
	nextLine    = "\u0085"
	nextLineWhy = "the character U+0085, which golangci-lint reads in golangci.yml as a line break: take it out"
)

// Merge is the SDK's merge, after the project's file is held to the path of the merge's file: the SDK would answer one
// at another path as a file of its own, and the preset alone as golangci.yml. The SDK takes a list the project writes
// whole, so the lists are then joined, or the project's file is refused with what it would take out (lists.go). The
// project's file may not move where paths are read from, and the merged file may not hold two keys that are one to the
// tool.
func (p *plug) Merge(r wire.MergeRequest) (wire.MergeResponse, error) {
	for i, f := range r.Project {
		if f.Path != mergeFile {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/project/%d", i), "the project's file is sent at %s, the path of the merge's file, not at %s", mergeFile, f.Path)
		}
	}
	at := slices.IndexFunc(r.Preset, func(f wire.File) bool { return f.Path == mergeFile })
	if at < 0 {
		return wire.MergeResponse{}, plugin.Refusedf("/preset", "the preset holds no %s", mergeFile)
	}
	if len(r.Project) > 1 {
		return wire.MergeResponse{}, plugin.Refusedf("/project/1", "the project holds %s twice", mergeFile)
	}
	// The SDK's Plugin.Merge merges a file named .json alone, and this one is JSON under the name golangci.yml, so it is
	// merged by the SDK's function.
	base, over, where := r.Preset[at].Data.Raw(), []byte("{}"), fmt.Sprintf("/preset/%d", at)
	if len(r.Project) == 1 {
		over, where = r.Project[0].Data.Raw(), "/project/0"
	}
	out, err := declarative.Merge(base, over, nil)
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf(where, "%v", err)
	}
	if bytes.Contains(out, []byte(nextLine)) {
		return wire.MergeResponse{}, plugin.Refusedf(where, "the file holds %s", nextLineWhy)
	}
	resp := wire.MergeResponse{Merged: true, Files: []wire.PresetFile{{Path: mergeFile, Text: string(out)}}}
	if len(r.Project) == 0 {
		return resp, nil
	}
	// The merge has refused a project file that is not JSON.
	theirs, err := document(r.Project[0].Data.Raw())
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	// Read as the tool reads it: a key written twice in two shapes or cases would not be the one the lists are held by.
	if _, _, err := settingsBlocks(theirs); err != nil {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
	}
	if movesPaths(theirs, "") {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%s is %s in the rulebook's file, so a path is read from the project root: the project's file cannot say otherwise", pathModeKey, pathMode)
	}
	preset, err := document(r.Preset[at].Data.Raw())
	if err != nil {
		return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/preset/%d", at), "%v", err)
	}
	merged, err := document([]byte(resp.Files[0].Text))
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
		resp.Files[0].Text = b.String() + "\n"
	}
	return resp, nil
}
