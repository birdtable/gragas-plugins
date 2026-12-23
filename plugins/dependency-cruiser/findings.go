package main

import (
	"encoding/json"
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Findings is the declarative read, each finding on the module its violation is from, and then checks of the report. A
// fixture with no read entry in its module list (none listed, a file named otherwise, or only listed for an import)
// ends the run as not run, as does one whose extension the info run's table does not mark readable. So does a report
// that says babelConfig, that marks a module as Node's own which is not in the list of builtin.go, or that does not mark
// a dependency written as one of them.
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
			CoreModule         bool   `json:"coreModule"`
			Dependencies       []struct {
				Module     string `json:"module"`
				Resolved   string `json:"resolved"`
				CoreModule bool   `json:"coreModule"`
			} `json:"dependencies"`
		} `json:"modules"`
		Summary struct {
			OptionsUsed map[string]json.RawMessage `json:"optionsUsed"`
		} `json:"summary"`
	}
	var runs [][]byte
	for _, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r.Stdout.Raw())
		}
	}
	var out, told []byte
	if len(runs) > 0 {
		out = runs[len(runs)-1]
	}
	if len(runs) > 1 {
		told = runs[0]
	}
	reads := extensions(told)
	if len(reads) == 0 {
		return no("depcruise --info printed no table of extensions, so which files it can read is not known")
	}
	for _, fixture := range req.Fixtures {
		if !readable(reads, fixture) {
			return no("dependency-cruiser says it has no compiler for " + fixture + ", so it was not cruised")
		}
	}
	if json.Unmarshal(out, &report) != nil {
		return no("the report of dependency-cruiser lists no modules that can be read, so the files it read are not known")
	}
	if v, ok := report.Summary.OptionsUsed["babelConfig"]; ok && string(v) != "null" {
		return no("the config sets babelConfig, which is not supported: take the key out")
	}
	if v, ok := report.Summary.OptionsUsed["extraExtensionsToScan"]; ok && string(v) != "null" && string(v) != "[]" {
		return no("the config sets extraExtensionsToScan, which is not supported: take the key out")
	}
	for _, m := range report.Modules {
		name, own := m.Source, !m.CoreModule || isNodes(m.Source)
		for _, d := range m.Dependencies {
			if own && d.CoreModule && !isWritten(d.Module, d.Resolved) {
				name, own = d.Module, false
			}
		}
		if !own {
			return no("the report marks " + name + " as one of Node's own modules, and it is not in the plugin's list of Node 22's module names")
		}
	}
	for _, m := range report.Modules {
		for _, d := range m.Dependencies {
			if !d.CoreModule && isWritten(d.Module, d.Module) {
				return no("the report does not mark " + d.Module + " as one of Node's own modules: take builtInModules out of the config and what it extends")
			}
		}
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

// colour is a terminal's colour sequence, which --info may print around its marks.
var colour = regexp.MustCompile("\x1b\\[[0-9;]*m")

// extensions is the table of --info: each extension the tool names, and whether it can read it there.
func extensions(info []byte) map[string]bool {
	reads := map[string]bool{}
	for _, line := range strings.Split(colour.ReplaceAllString(string(info), ""), "\n") {
		if f := strings.Fields(line); len(f) == 2 && strings.HasPrefix(f[1], ".") {
			reads[f[1]] = f[0] == "✔"
		}
	}
	return reads
}

// readable is whether the longest extension of the table that ends the file's name is one the tool can read.
func readable(reads map[string]bool, file string) bool {
	longest := ""
	for ext := range reads {
		if strings.HasSuffix(file, ext) && len(ext) > len(longest) {
			longest = ext
		}
	}
	return reads[longest]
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
