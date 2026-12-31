package main

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// second.go is two configs of ESLint's in one folder. gragas hands over every one a folder holds to compare, and ESLint
// reads one of them.

// configNames are the files ESLint looks for in a folder, in its order: it reads the first that is there. plugin.json's
// config.files is this list, so that gragas takes the same one.
var configNames = []string{"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts", "eslint.config.mts", "eslint.config.cts"}

// judged is the plugin with a folder's unread configs left out of what it is handed.
type judged struct{ Eslint }

// passedOver is each path ESLint does not read, by the one of its folder that it does. A file the one read names by
// its own name, up to a closing quote, is kept: it imports it.
func passedOver(paths []string, text func(at string) string) map[string]string {
	first := map[string]string{}
	for _, p := range paths {
		rank := slices.Index(configNames, path.Base(p))
		if rank < 0 {
			continue
		}
		if have, ok := first[path.Dir(p)]; !ok || rank < slices.Index(configNames, path.Base(have)) {
			first[path.Dir(p)] = p
		}
	}
	out := map[string]string{}
	for _, p := range paths {
		read, ok := first[path.Dir(p)]
		if ok && p != read && slices.Contains(configNames, path.Base(p)) && !strings.Contains(text(read), path.Base(p)+`"`) && !strings.Contains(text(read), path.Base(p)+"'") {
			out[p] = read
		}
	}
	return out
}

func readOnly(config []wire.Config) []wire.Config {
	var paths []string
	texts := map[string]string{}
	for _, f := range config {
		paths = append(paths, f.Path)
		if f.Data != nil {
			texts[f.Path] = string(f.Data.Raw())
		}
	}
	left := passedOver(paths, func(at string) string { return texts[at] })
	return slices.DeleteFunc(slices.Clone(config), func(f wire.Config) bool { return left[f.Path] != "" })
}

// Plan is Eslint's over the configs ESLint reads, so that no folder is probed for a file it never reads.
func (j judged) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	req.Config = readOnly(req.Config)
	return j.Eslint.Plan(req)
}

// Entries is Eslint's over the same.
func (j judged) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	req.Config = readOnly(req.Config)
	return j.Eslint.Entries(req)
}

// Compare is Eslint's over the same, with a row for each config passed over that says which one is judged.
func (j judged) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	var paths []string
	texts := map[string]string{}
	for _, f := range req.Own {
		paths = append(paths, f.Path)
		texts[f.Path] = string(f.Data.Raw())
	}
	left := passedOver(paths, func(at string) string { return texts[at] })
	req.Own = slices.DeleteFunc(slices.Clone(req.Own), func(f wire.File) bool { return left[f.Path] != "" })
	out, err := j.Eslint.Compare(req)
	if err != nil {
		return out, err
	}
	for _, p := range paths {
		if read := left[p]; read != "" {
			out.Unseen = append(out.Unseen, wire.Unread{File: p, Why: "ESLint reads " + path.Base(read) + " in this folder and not this file, so " + read + " is judged and nothing set here is"})
		}
	}
	return out, nil
}
