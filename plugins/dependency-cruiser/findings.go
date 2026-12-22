package main

import (
	"encoding/json"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Findings is the declarative read, each finding on the module its violation is from, and then a check of the report's
// module list: a fixture with no read entry there (none listed, a file named otherwise, or only listed for an import)
// ends the run as not run. One given by name is read though excluded or with no compiler for it: not told apart yet.
func (c Cruiser) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	resp, err := c.Plugin.Findings(req)
	if err != nil || !resp.Ran {
		return resp, err
	}
	for i, f := range resp.Findings {
		resp.Findings[i].Path = cut(f.Path, req.Scratch)
	}
	no := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	var report struct {
		Modules []struct {
			Source             string `json:"source"`
			Followable         *bool  `json:"followable"`
			CouldNotResolve    bool   `json:"couldNotResolve"`
			MatchesDoNotFollow bool   `json:"matchesDoNotFollow"`
		} `json:"modules"`
	}
	var out []byte
	for _, r := range req.Have {
		if r.Kind == wire.KindRun {
			out = r.Stdout.Raw()
		}
	}
	if json.Unmarshal(out, &report) != nil {
		return no("the report of dependency-cruiser lists no modules that can be read, so the files it read are not known")
	}
	cruised := map[string]bool{}
	outside := false
	for _, m := range report.Modules {
		at := cut(m.Source, req.Scratch)
		// An unread entry, one the tool lists only because another imports the file, proves nothing by itself.
		if (m.Followable == nil || *m.Followable) && !m.CouldNotResolve && !m.MatchesDoNotFollow {
			cruised[at] = true
		}
		outside = outside || at == m.Source && (strings.HasPrefix(at, "/") || strings.HasPrefix(at, "../"))
	}
	for _, fixture := range req.Fixtures {
		if cruised[strings.TrimPrefix(fixture, "./")] {
			continue
		}
		if outside {
			return no("dependency-cruiser named a file that is not under the scratch folder as the run named it (it may print the folder's resolved name), so " + fixture + " is not known to be cruised")
		}
		return no("dependency-cruiser listed no module for " + fixture + ", so it was not cruised")
	}
	return resp, nil
}

// cut is path without the scratch folder. Where the folder is a Windows one, with a drive letter or a share name, \ is
// read as / in both before the cut: the request names the folder with /. A path that is not under the folder is as it
// was, except that such a Windows run has / between its folders, as a fixture does.
func cut(path, dir string) string {
	d := strings.ReplaceAll(dir, `\`, "/")
	if !strings.HasPrefix(d, "//") && (len(d) < 2 || d[1] != ':') {
		return scratch.Path(path, dir)
	}
	return scratch.Path(strings.ReplaceAll(path, `\`, "/"), d)
}
