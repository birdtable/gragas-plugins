package main

import (
	"fmt"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// mergeFile is the file of the merge, the manifest's merge.file and the adapter's preset path. The project's own lines
// are sent at this same path, not at the path of merge.project; a person edits them in project.json, and the engine
// sends that file under this name.
const mergeFile = "golangci.json"

// Merge is the SDK's merge, after the project's file is held to the path of the merge's file: the SDK would answer one
// at another path as a file of its own, and the preset alone as golangci.json. The project's file may not move where
// paths are read from, and the merged file may not hold two keys that are one to the tool.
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
	if movesPaths(theirs, "") {
		return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%s is %s in the rulebook's file, so a path is read from the module's root: the project's file cannot say otherwise", pathModeKey, pathMode)
	}
	for _, f := range resp.Files {
		root, err := document([]byte(f.Text))
		if err == nil {
			_, err = fold(root)
		}
		if err != nil {
			return wire.MergeResponse{}, plugin.Refusedf("/project/0", "%v", err)
		}
	}
	return resp, nil
}
