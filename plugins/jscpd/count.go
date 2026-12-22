package main

import (
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// jscpd does not say which of its files it did not read, and one too short to hold a clone is none of the files its
// report counts. So the check is followed by counting runs: the same files and config with no shortest clone, where
// the report counts every file jscpd can read. `ignore` is kept: a file it leaves out is not counted.

// blockFormats are the formats, and their extensions, whose files jscpd counts once more for each block of code in
// them. Each such file is counted in a run of its own, so that its blocks cannot stand for a file that was not read.
var blockFormats = []string{"astro", "markdown", "md", "mkd", "svelte", "vue"}

// The limits of a plan, as the contract holds them.
const (
	roundSteps = 16
	rounds     = 3
)

func countReport(i int) string { return fmt.Sprintf("gragas-count-%d/jscpd.json", i) }

// counted are the files of each counting run: all the plain ones together, then each file with blocks alone.
func counted(s settings, fixtures []string) [][]string {
	// A config that maps names to formats can give any file blocks, so each is then counted alone.
	mapped, _ := json.Marshal([]any{s.options["formatsExts"], s.options["formatsNames"]})
	// Case is put aside: jscpd lowers it in places, and a match too many only counts more files alone.
	text := strings.ToLower(string(mapped))
	all := slices.ContainsFunc(blockFormats, func(f string) bool { return strings.Contains(text, f) })
	var together []string
	var alone [][]string
	seen := map[string]bool{}
	for _, f := range fixtures {
		switch {
		case seen[f]:
		case all || slices.Contains(blockFormats, strings.ToLower(strings.TrimPrefix(path.Ext(f), "."))):
			alone = append(alone, []string{f})
		default:
			together = append(together, f)
		}
		seen[f] = true
	}
	if together != nil {
		return append([][]string{together}, alone...)
	}
	return alone
}

// countRun is the counting run i over files. The config is the one the check ran with, which the check has placed.
func countRun(i int, config string, files []string) *wire.Run {
	report := countReport(i)
	argv := []string{"--config", config, "--no-gitignore", "--no-tips", "--silent", "--reporters", "json",
		"--output", path.Dir(report), "--report-name", "jscpd",
		"--min-tokens", "0", "--min-lines", "0", "--max-size", maxSize, "--"}
	return &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: append(argv, files...), Collect: []string{report}}
}

// unreadFiles says why the counting runs do not show that every file was read, "" where they do.
func unreadFiles(s settings, fixtures []string, runs []wire.Result, dir string) string {
	groups := counted(s, fixtures)
	if len(runs) != len(groups) {
		return fmt.Sprintf("jscpd's %d counting runs did not all happen", len(groups))
	}
	read, given := 0, 0
	for i, files := range groups {
		run := &runs[i]
		if run.Cut != nil && *run.Cut {
			return "jscpd's output was cut short, so it is not the whole run"
		}
		exit := exitOf(run)
		at := slices.IndexFunc(run.Files, func(f wire.File) bool { return f.Path == countReport(i) })
		if exit != 0 || at < 0 {
			return failure(run, exit, dir)
		}
		var report struct {
			Statistics struct {
				Total struct {
					Sources *int `json:"sources"`
				} `json:"total"`
			} `json:"statistics"`
		}
		if json.Unmarshal(run.Files[at].Data.Data, &report) != nil || report.Statistics.Total.Sources == nil {
			return "jscpd's counting report does not say how many files it read"
		}
		n := *report.Statistics.Total.Sources
		switch {
		case len(files) == 1:
			n = min(n, 1)
		case n > len(files):
			return fmt.Sprintf("jscpd counted %d files where it was given %d", n, len(files))
		}
		read, given = read+n, given+len(files)
	}
	if read < given {
		return fmt.Sprintf("jscpd read %d of %d files: it does not read a file of no format it knows, one that is not UTF-8, a symlink, one `ignore` leaves out, a second name of a file it was already given or an empty markdown or component file", read, given)
	}
	return ""
}
