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
// at another path as a file of its own, and the preset alone as golangci.json.
func (p *plug) Merge(r wire.MergeRequest) (wire.MergeResponse, error) {
	for i, f := range r.Project {
		if f.Path != mergeFile {
			return wire.MergeResponse{}, plugin.Refusedf(fmt.Sprintf("/project/%d", i), "the project's file is sent at %s, the path of the merge's file, not at %s", mergeFile, f.Path)
		}
	}
	return p.Plugin.Merge(r)
}
