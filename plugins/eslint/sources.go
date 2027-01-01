package main

import (
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// mostImports is how many files a read takes beside the built file. Each takes a step a print could have had.
const mostImports = 12

// sources is what a read of a config takes in beside it: the built file, and the files the config and they import.
type sources struct {
	// files are those read so far, each at its path below the config's folder, the built file with its own objects out.
	files []wire.Config
	// built is the built file's text, nil where the config does not import it or it is not read yet.
	built []byte
	// asks is every file a read step was or is to be asked for, first those in hand. first is how many the first round
	// asks for.
	asks, pending []string
	first         int
	// levels is how many files each link of the longest chain of imports asks for, a round each.
	levels []int
}

// sourcesOf is the sources of a config, as far as the read steps of have tell them. The steps ask for the built file,
// then for what the config imports, then for what those import, and the results stand in that order.
func sourcesOf(config []wire.Config, have []wire.Result) (sources, error) {
	var s sources
	var reads []wire.Result
	for _, r := range have {
		if r.Kind == wire.KindRead {
			reads = append(reads, r)
		}
	}
	var next []string
	if takesBuilt(config) {
		next = append(next, builtRead)
	}
	var direct []string
	// a config ESLint passes over for another is not read, so what it imports is not asked for
	for _, f := range readOnly(config) {
		if f.Data == nil {
			continue
		}
		found, err := imported("", f.Data.Text())
		if err != nil {
			return s, plugin.Refusedf("/config/0/data/text", "the config file %q cannot be read with what it imports: %v", f.Path, err)
		}
		direct = append(direct, found...)
	}
	slices.Sort(direct)
	next = append(next, slices.Compact(direct)...)
	s.first = len(next)
	for len(next) > 0 {
		level := next
		next = nil
		s.asks = append(s.asks, level...)
		s.levels = append(s.levels, len(level))
		imports := len(s.asks)
		if takesBuilt(config) {
			imports--
		}
		if imports > mostImports {
			return s, plugin.Refusedf("/config/0/data/text", "the config takes in more than %d files by relative paths, and a read follows no more: %q is past it", mostImports, s.asks[len(s.asks)-1])
		}
		for i := len(s.asks) - len(level); i < len(s.asks); i++ {
			ask := s.asks[i]
			if i >= len(reads) {
				s.pending = append(s.pending, ask)
				continue
			}
			if len(reads[i].Files) == 0 {
				return s, missing(ask)
			}
			data := reads[i].Files[0].Data.Data
			if ask == builtRead {
				s.built = ownObjects.ReplaceAll(data, []byte("{\n}"))
				s.files = append(s.files, wire.Config{Path: ask, Data: &wire.Bytes{Data: s.built}})
				if err := checkBuilt(string(data)); err != nil {
					return s, err
				}
				continue
			}
			s.files = append(s.files, wire.Config{Path: ask, Data: &wire.Bytes{Data: data}})
			found, err := imported(ask, string(data))
			if err != nil {
				return s, plugin.Refusedf("/config/0/data/text", "the file %s, which the config takes in, cannot be read with what it imports: %v", ask, err)
			}
			for _, file := range found {
				if !slices.Contains(s.asks, file) && !slices.Contains(next, file) {
					next = append(next, file)
				}
			}
		}
		slices.Sort(next)
	}
	return s, nil
}

// missing is the refusal of a read step that brought no file.
func missing(ask string) error {
	if ask == builtRead {
		return plugin.Refusedf("/config/0/data/text", "the config imports %s, which is not among the tracked files of its folder: add it to git", builtRead)
	}
	return plugin.Refusedf("/config/0/data/text", "the config takes in %s, which is not given to the read: it is not a plain file git tracks, so add it to git, or it is a link, which is not followed", ask)
}
