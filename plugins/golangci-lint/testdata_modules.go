package main

import (
	"path"
	"slices"
	"strings"
)

// A module of its own under a folder named testdata is test data: go leaves testdata out of ./..., so the tool's run
// over a project never looks at it. Its files stay where they lie and none is linted: gragas runs the tool with go.work
// off, so no go.work holds such a module either. Any other module below the root fails the run, so none of its files
// passes unread.

// rootMod is the path of the go.mod of the module a run starts in.
const rootMod = "go.mod"

// allTestdata is why a run whose named files are all left out did not run.
const allTestdata = "every named file is of a module under testdata, which golangci-lint does not lint"

// ownFiles is the named files without those of a module under a folder named testdata whose go.mod is named.
func ownFiles(files []string) []string {
	var modules []string
	for _, f := range files {
		if d := path.Dir(f); isGoMod(f) && slices.Contains(strings.Split(d, "/"), "testdata") {
			modules = append(modules, d+"/")
		}
	}
	if modules == nil {
		return files
	}
	return slices.DeleteFunc(slices.Clone(files), func(f string) bool {
		return slices.ContainsFunc(modules, func(m string) bool { return strings.HasPrefix(f, m) })
	})
}
