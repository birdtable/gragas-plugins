package main

import (
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// depth is how many bases one behind the other a config read follows: a plan has three rounds, the last of them the
// run's.
const depth = 2

// closure is what a config read still has to ask for before tsc can read the config: the files of the project that it
// extends, and that those extend, which no round has given yet. A config's path is its path from the project's root,
// and a read step's glob is one too. Outside the config's folder only a .json file named in full, or the built file, is
// served. A base outside the project is refused: nothing places a file there.
func closure(config wire.Config, round int, have []wire.Result) ([]wire.Step, error) {
	found := map[string][]byte{}
	for _, r := range have {
		if r.Kind == wire.KindRead {
			for _, f := range r.Files {
				found[f.Path] = f.Data.Data
			}
		}
	}
	var steps []wire.Step
	seen := map[string]bool{}
	var follow func(name string, data []byte, at int) error
	follow = func(name string, data []byte, at int) error {
		paths, err := extendedPaths(refusedAt, name, data, true)
		if err != nil {
			return err
		}
		for _, to := range paths {
			target := path.Join(path.Dir(name), to)
			switch {
			case strings.HasPrefix(to, ".") && (target == ".." || strings.HasPrefix(target, "../")):
				return plugin.Refusedf(refusedAt, "the config file %q: it extends %q, which is outside the project, and nothing there is read", name, to)
			case !strings.HasPrefix(to, "./") && !strings.HasPrefix(to, "../"), target == ".", strings.ContainsAny(target, `*?[]{}\`):
				return plugin.Refusedf(refusedAt, "the config file %q reaches beyond the project's files: it extends %q, and only a file named by its path from the config, beginning ./ or ../, is read", name, to)
			case at >= depth:
				return plugin.Refusedf(refusedAt, "the config file %q extends %q, more than %d bases one behind the other, which is not followed", name, to, depth)
			}
			// tsc tries the path as written, then with .json after it.
			names := []string{target}
			if !strings.HasSuffix(target, ".json") {
				names = append(names, target+".json")
			}
			if top := path.Dir(config.Path); top != "." && !strings.HasPrefix(target, top+"/") {
				names = slices.DeleteFunc(names, func(n string) bool { return !strings.HasSuffix(n, ".json") })
			}
			i := slices.IndexFunc(names, func(n string) bool { _, ok := found[n]; return ok })
			switch {
			case i >= 0:
				if err := follow(names[i], found[names[i]], at+1); err != nil {
					return err
				}
			case round > at:
				return plugin.Refusedf(refusedAt, "the config file %q extends %q, and %q is not a tracked file", name, to, target)
			default:
				for _, n := range names {
					if !seen[n] {
						seen[n] = true
						steps = append(steps, wire.Step{Read: &wire.Read{Glob: n}})
					}
				}
			}
		}
		return nil
	}
	if config.Data == nil {
		return nil, nil
	}
	if err := follow(config.Path, config.Data.Raw(), 0); err != nil {
		return nil, err
	}
	return steps, nil
}
