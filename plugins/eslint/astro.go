package main

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// .astro files are linted only where an entry names them: astro-eslint-parser reads them, its script blocks left out, so
// a project with no such entry installs nothing more. A rule that needs types, or stands on TypeScript files alone,
// holds in none of them.

const (
	astroFiles   = "**/*.astro"
	astroPackage = "astro-eslint-parser"
	astroImport  = "import astroParser from \"" + astroPackage + "\";\n"
	astroTyped   = "astro-typed"
	astroProbe   = "probe.astro"
)

// astroObject lets ESLint read .astro files: the frontmatter by typescript-eslint's parser.
const astroObject = "  {\n    \"files\": [\n      \"" + astroFiles + "\"\n    ],\n    \"languageOptions\": {\n      \"parser\": astroParser,\n" +
	"      \"parserOptions\": {\n        \"parser\": tseslint.parser,\n        \"extraFileExtensions\": [\n          \".astro\"\n        ],\n" +
	"        \"sourceType\": \"module\"\n      }\n    }\n  }"

func namesAstro(glob string) bool { return strings.HasSuffix(glob, ".astro") }

// astro says whether a glob of the scope names .astro files, and whether each of its alternatives does.
func (s scope) astro() (some, every bool) {
	every = len(s.within) > 0
	for _, all := range s.within {
		named := slices.ContainsFunc(all, namesAstro)
		some, every = some || named, every && named
	}
	return some, some && every
}

// linted is the files of the languages the scope is for: what an object of no special kind names.
func (s scope) linted() []string {
	some, every := s.astro()
	switch {
	case every:
		return []string{astroFiles}
	case some:
		return []string{flatFiles, astroFiles}
	}
	return []string{flatFiles}
}

// untypedIn takes out of the entries those no file of an .astro scope can hold, and says each of their rules.
func untypedIn(entries []wire.PresetEntry, at scope) ([]wire.PresetEntry, []wire.NotDone, error) {
	if _, every := at.astro(); !every {
		return entries, nil, nil
	}
	var kept []wire.PresetEntry
	var lost []wire.NotDone
	for _, e := range entries {
		typed, err := needsTypes(e.Key)
		if err != nil {
			return nil, nil, err
		}
		if !typed && !typeScriptAlone(e.Key) {
			kept = append(kept, e)
			continue
		}
		for _, rule := range e.Rules {
			lost = append(lost, wire.NotDone{Rule: rule, What: astroTyped, Folders: []string{},
				Why: e.Key + " holds in TypeScript files alone, so it is not written for .astro files"})
		}
	}
	return kept, lost, nil
}

// withAstroProbes adds, where the config or the built file names astro, a print of an .astro file at the root and in
// each folder of the reading. They come after every other probe, so that the order of those stands as it was.
func withAstroProbes(read reading, config []wire.Config, built []byte, reads int) reading {
	named := bytes.Contains(built, []byte("astro")) || slices.ContainsFunc(config, func(f wire.Config) bool {
		return f.Data != nil && strings.Contains(f.Data.Text(), "astro")
	})
	if !named {
		return read
	}
	room := stepsInARound*rounds - reads - len(read.issued)
	if reads > 0 {
		// the first round holds no more than what was known without the built file
		room = min(reads+len(probed(config)), stepsInARound) + stepsInARound*(rounds-1) - reads - len(read.issued)
	}
	for _, dir := range append([]string{""}, read.dirs...) {
		if room <= 0 {
			read.left = append(read.left, "not printed: "+dir+astroProbe)
			continue
		}
		read.issued, room = append(read.issued, dir+astroProbe), room-1
	}
	return read
}

// probedFiles are the probes of the call's prints, in their order.
func (r compareRequest) probedFiles() []string {
	if r.files == nil {
		return probes
	}
	return r.files
}

// comparedByLanguage is compare, with the entries for .astro files held to the prints of the .astro probes and the
// others to the JavaScript and TypeScript ones.
func (e Eslint) comparedByLanguage(r compareRequest, printed, placed map[string][]wire.Result) compareResponse {
	plain, astro := r, r
	plain.Packages, astro.Packages = nil, nil
	for _, pkg := range r.Packages {
		var others, ours []packageEntry
		for _, entry := range pkg.Entries {
			some := slices.ContainsFunc(entry.Files, namesAstro)
			every := some && !slices.ContainsFunc(entry.Files, func(g string) bool { return !namesAstro(g) })
			if !every {
				others = append(others, entry)
			}
			// a rule of TypeScript files alone is written for no .astro file
			if typed, err := needsTypes(entry.Key); some && err == nil && !typed && !typeScriptAlone(entry.Key) {
				ours = append(ours, entry)
			}
		}
		if len(ours) > 0 {
			held := pkg
			held.Entries = ours
			astro.Packages = append(astro.Packages, held)
		}
		pkg.Entries = others
		plain.Packages = append(plain.Packages, pkg)
	}
	out := e.compare(plain)
	if len(astro.Packages) == 0 {
		return out
	}
	astro.Printed, astro.Placed, astro.Half, astro.files, astro.astro = printed, placed, nil, []string{astroProbe}, true
	more := e.compare(astro)
	out.Lines = bothRows(out.Lines, more.Lines)
	out.Missing = bothRows(out.Missing, more.Missing)
	out.Unread = bothRows(out.Unread, more.Unread)
	out.Unseen = bothRows(out.Unseen, more.Unseen)
	return out
}

// bothRows is the rows of both, a row the first has not said once more.
func bothRows[T any](rows, more []T) []T {
	said := map[string]bool{}
	for _, row := range rows {
		b, _ := json.Marshal(row)
		said[string(b)] = true
	}
	for _, row := range more {
		if b, _ := json.Marshal(row); !said[string(b)] {
			rows = append(rows, row)
		}
	}
	return rows
}
