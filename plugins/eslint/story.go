package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rules of eslint-plugin-storybook stand on files of their own, as its configs have them (11.0.6): story files, and
// for the one on addons the main file of .storybook. The preset writes them there, and a config read of a config that
// names storybook takes them from the prints of such files.
const (
	storyPrefix = "storybook/"
	addonsRule  = storyPrefix + "no-uninstalled-addons"
	mainFiles   = ".storybook/main.@(js|cjs|mjs|ts)"
)

var storyFiles = []string{"**/*.stories.@(ts|tsx|js|jsx|mjs|cjs)", "**/*.story.@(ts|tsx|js|jsx|mjs|cjs)"}

// storyProbes are the files printed for storybook's rules: a story file of each kind, and the main file.
var storyProbes = []string{"probe.stories.js", "probe.stories.ts", ".storybook/main.js"}

// rootProbes is the files at the root a config read prints: the plain ones, and storybook's where the config names it.
func rootProbes(config []wire.Config) []string {
	out := slices.Clone(probes)
	if slices.ContainsFunc(config, func(f wire.Config) bool { return f.Data != nil && strings.Contains(f.Data.Text(), "storybook") }) {
		out = append(out, storyProbes...)
	}
	return out
}

// withStories puts the entries of storybook's rules from the prints of its own files in place of those of the plain
// files: of a rule both story prints hold, the weaker. runs are the indexes in have of the prints of storyProbes.
func (e Eslint) withStories(req wire.EntriesRequest, runs []int, resp wire.EntriesResponse) (wire.EntriesResponse, error) {
	byKey := map[string]wire.Entry{}
	for n, probe := range storyProbes {
		at := runs[n]
		if r := req.Have[at]; r.Exit != nil && *r.Exit == 0 && r.Stdout != nil && strings.TrimSpace(string(r.Stdout.Raw())) == "undefined" {
			continue
		}
		upTo := req
		upTo.Have = req.Have[:at+1]
		printed, err := e.printed(upTo)
		if err != nil {
			return resp, err
		}
		for _, entry := range printed.Entries {
			if !strings.HasPrefix(entry.Key, storyPrefix) || (entry.Key == addonsRule) != (probe == storyProbes[2]) {
				continue
			}
			if held, ok := byKey[entry.Key]; !ok || strength(entry) < strength(held) {
				byKey[entry.Key] = entry
			}
		}
	}
	out := slices.DeleteFunc(resp.Entries, func(entry wire.Entry) bool { return strings.HasPrefix(entry.Key, storyPrefix) })
	for _, entry := range byKey {
		out = append(out, entry)
	}
	slices.SortFunc(out, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	resp.Entries = out
	return resp, nil
}
