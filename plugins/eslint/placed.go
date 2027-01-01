package main

import (
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// inScratch is what a plan writes before the path of a file in the run's scratch folder.
const inScratch = "{scratch}/"

// fromBuilt is the start of every path the built file writes from the project's root.
const fromBuilt = "import.meta.dirname + \"" + upToRoot

// whereBuiltStands has a run of the built file run it where a project has it. A proof of an example hands the built file
// over at the top of the scratch folder, and the paths it writes from the root would start three folders above that:
// no zone would match a file, and a bad example would pass. So the same bytes are placed at builtRead and -c names
// them. A config that writes such a path and is not the built file as built has no place known to be right for it, and
// is refused.
func whereBuiltStands(run *wire.Run, config []wire.Config) error {
	at := slices.Index(run.Argv, "-c")
	if at < 0 || at+1 >= len(run.Argv) {
		return nil
	}
	name, ok := strings.CutPrefix(run.Argv[at+1], inScratch)
	i := slices.IndexFunc(config, func(f wire.Config) bool { return f.Path == name })
	// at builtRead the file stands where it was written for
	if !ok || i < 0 || name == builtRead || config[i].Data == nil {
		return nil
	}
	if name != builtPath || !asBuilt(config[i]) {
		if !strings.Contains(string(config[i].Data.Raw()), fromBuilt) {
			return nil
		}
		return plugin.Refusedf(fmt.Sprintf("/config/%d/data/text", i), "%s writes paths from %s, and is not that file as gragas built it: ESLint was not run, since they would start at another folder than the repository's root", name, builtRead)
	}
	// a placed file never goes over one of the set
	if held := slices.IndexFunc(config, func(f wire.Config) bool { return f.Path == builtRead }); held < 0 {
		run.Place = append(run.Place, wire.File{Path: builtRead, Data: *config[i].Data})
	} else if config[held].Data == nil || string(config[held].Data.Raw()) != string(config[i].Data.Raw()) {
		return plugin.Refusedf(fmt.Sprintf("/config/%d/data/text", i), "%s is a built file and %s holds another: ESLint was not run", name, builtRead)
	}
	run.Argv = slices.Clone(run.Argv)
	run.Argv[at+1] = inScratch + builtRead
	return nil
}

// packageJSON is what a run finds at the top of its scratch folder where nobody brought one.
const packageJSON = `{ "name": "pair", "private": true }` + "\n"

// placedPackage is the package.json a run places: one, where a config of the set names the rule that reads the
// dependencies a package declares, and neither the set nor the files of the run hold one in any folder. gragas refuses
// a step that places a file over an example's own, and the rule reads the nearest one above a file.
func placedPackage(config []wire.Config, fixtures []string) []wire.File {
	held := func(p string) bool { return path.Base(p) == "package.json" }
	if slices.ContainsFunc(fixtures, held) || slices.ContainsFunc(config, func(f wire.Config) bool { return held(f.Path) }) ||
		!slices.ContainsFunc(config, func(f wire.Config) bool {
			return f.Data != nil && strings.Contains(string(f.Data.Raw()), "import-x/no-extraneous-dependencies")
		}) {
		return nil
	}
	return []wire.File{{Path: "package.json", Data: wire.Bytes{Data: []byte(packageJSON)}}}
}
