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
// and a read step's glob is one too. A file there whose ending is not of the tool's is refused by gragas, so the .json
// beside it is never taken for it. A base outside the project is refused: nothing places a file there.
//
// A result does not say what its read asked for, so the earlier rounds are gone through again to learn it.
func closure(config wire.Config, round int, have []wire.Result) ([]wire.Step, error) {
	asked := map[string]bool{}
	for k := range round {
		before := slices.DeleteFunc(slices.Clone(have), func(r wire.Result) bool { return r.Round >= k })
		steps, err := missing(config, k, before, asked)
		if err != nil {
			return nil, err
		}
		for _, s := range steps {
			asked[s.Read.Glob] = true
		}
	}
	return missing(config, round, have, asked)
}

// missing is the reads of one round, with asked the names the rounds before it asked for.
func missing(config wire.Config, round int, have []wire.Result, asked map[string]bool) ([]wire.Step, error) {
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
			// tsc tries the path as written, then with .json after it, so the .json is taken only where the path as
			// written was asked for and did not come.
			names := []string{target}
			if !strings.HasSuffix(target, ".json") {
				names = append(names, target+".json")
			}
			i := slices.IndexFunc(names, func(n string) bool { _, ok := found[n]; return ok })
			switch {
			case i == 0 || i > 0 && asked[target]:
				if err := follow(names[i], found[names[i]], at+1); err != nil {
					return err
				}
			case i < 0 && round > at:
				return plugin.Refusedf(refusedAt, "the config file %q extends %q, and %q is not a tracked file", name, to, target)
			default:
				for _, n := range names {
					if _, held := found[n]; !held && !seen[n] {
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
