package main

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// beyond matches an import, a dynamic import or a require of a file by a relative or absolute specifier. The plan places
// one config file in its scratch folder, so such a specifier names a file that is not there: the config reaches beyond
// its one file, and the plan refuses it rather than let the run fail on a path of the caller's tree.
var beyond = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:\.{1,2}/|/)[^"']*)["']`)

// refuseReachingConfig refuses a config whose content imports or requires a file beside it or above it, other than
// the specifiers in let. The refusal names the config's data, so gragas can say which file of the project held it.
func refuseReachingConfig(config []wire.Config, let ...string) error {
	for i, f := range config {
		if f.Data == nil {
			continue
		}
		for _, m := range beyond.FindAllStringSubmatch(f.Data.Text(), -1) {
			switch {
			case slices.Contains(let, m[1]):
			case len(let) > 0 && strings.HasPrefix(m[1], "../") && strings.HasSuffix(m[1], builtTarget[1:]):
				return plugin.Refusedf(fmt.Sprintf("/config/%d/data/text", i), "the config file %q imports the built file %q from above its folder, and only what is in the config's own folder is read", f.Path, m[1])
			default:
				return plugin.Refusedf(fmt.Sprintf("/config/%d/data/text", i), "the config file %q reaches beyond its one file: it imports %q, and the plan places only the config", f.Path, m[1])
			}
		}
	}
	return nil
}

// takesBuilt is whether a config imports the built file, by the line build gives.
func takesBuilt(config []wire.Config) bool {
	return slices.ContainsFunc(config, func(f wire.Config) bool {
		return f.Data != nil && slices.ContainsFunc(beyond.FindAllStringSubmatch(f.Data.Text(), -1), func(m []string) bool { return m[1] == builtTarget })
	})
}

// builtRead is the glob of the read step that brings the built file beside a config that imports it.
var builtRead = strings.TrimPrefix(builtTarget, "./")

// readBuilt holds the built file a read brought to what a config read needs of it, and answers have without its reads.
func readBuilt(have []wire.Result) ([]wire.Result, error) {
	var runs []wire.Result
	found := false
	for _, r := range have {
		if r.Kind != wire.KindRead {
			runs = append(runs, r)
			continue
		}
		for _, f := range r.Files {
			found = true
			if m := beyond.FindStringSubmatch(f.Data.Text()); m != nil {
				return nil, plugin.Refusedf("/config/0/data/text", "the built file %s imports %q, and no file beside it is read", builtRead, m[1])
			}
		}
	}
	if !found {
		return nil, plugin.Refusedf("/config/0/data/text", "the config imports %s, which is not among the tracked files of its folder: add it to git", builtRead)
	}
	return runs, nil
}
