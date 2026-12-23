package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The reasons a file was not read, in the plugin's own words: nothing gitleaks prints reaches an answer.
const (
	byPath     = "skipped by path"
	binary     = "binary"
	archive    = "archive"
	permission = "no permission"
	symlink    = "symlink"
	failed     = "an error while scanning"
)

// unnamed stands for a file a log line does not name, or names outside the folder scanned.
const unnamed = "a file the log does not name"

// archiveParts and archiveExts are how gitleaks 8.30.1 knows an archive, which it does not open at archive depth 0 and
// says so only at trace level: by name, as its library (mholt/archives 0.1.2, the Match of each format) tells it. A
// name holding one of the parts anywhere is one, and so is a name ending in one of the extensions.
var (
	archiveParts = []string{".7z", ".br", ".bz2", ".gz", ".lz4", ".rar", ".s2", ".sz", ".tar", ".xz", ".zip", ".zst", ".zz"}
	archiveExts  = []string{".lz", ".mz"}
)

func isArchive(file string) bool {
	name := strings.ToLower(path.Base(file))
	return slices.ContainsFunc(archiveParts, func(p string) bool { return strings.Contains(name, p) }) ||
		slices.Contains(archiveExts, filepath.Ext(name))
}

// logLine is a line of gitleaks's log: its level, then its message and fields.
var logLine = regexp.MustCompile(`^\S+ (TRC|DBG|INF|WRN|ERR|FTL|PNC) (.*)$`)

// notRead is why a log line says a file was not read, and empty when it says no such thing. An empty file is read.
func notRead(level, text string) string {
	skip := func(what string) bool { return strings.HasPrefix(text, "skipping "+what) }
	bad := level == "WRN" || level == "ERR" || level == "FTL" || level == "PNC"
	switch {
	case skip("empty file"):
		return ""
	case skip("binary file"):
		return binary
	case skip("file: global allowlist"), skip("directory: global allowlist"):
		return byPath
	case bad && strings.Contains(text, "permission denied"):
		return permission
	case skip("symlink"):
		return symlink
	case skip("archive"), skip("unknown archive"):
		return archive
	case level == "ERR", level == "FTL", level == "PNC":
		return failed
	case bad && (skip("") || strings.Contains(text, "could not") || strings.Contains(text, "issue reading")):
		return failed
	}
	return ""
}

// logPath is the path field of a log line, empty when it has none.
func logPath(text string) string {
	i := strings.LastIndex(" "+text, " path=")
	if i < 0 {
		return ""
	}
	v := (" " + text)[i+len(" path="):]
	if quoted, err := strconv.QuotedPrefix(v); err == nil {
		s, _ := strconv.Unquote(quoted)
		return s
	}
	v, _, _ = strings.Cut(v, " ")
	return v
}

// unread is each fixture the run did not scan, with the reason: an archive by its name, and what the log says was
// skipped or failed. A skipped folder takes every fixture under it. A line about a file in the scratch folder that
// holds no fixture and is no config (the default allowlist skips the config) is named too: the scan was not of what
// was placed.
func unread(run *wire.Result, fixtures []string, dir string, configs ...string) map[string]string {
	out := map[string]string{}
	for _, f := range fixtures {
		if isArchive(f) {
			out[f] = archive
		}
	}
	for _, line := range strings.Split(colour.ReplaceAllString(run.Stderr.Text(), ""), "\n") {
		m := logLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		why := notRead(m[1], m[2])
		if why == "" {
			continue
		}
		p, in := inScratch(logPath(m[2]), dir)
		if !in {
			out[unnamed] = why
			continue
		}
		known := slices.Contains(configs, p)
		for _, f := range fixtures {
			switch {
			case f == p || strings.HasPrefix(f, p+"/"):
				known = true
				out[f] = why
			case strings.HasPrefix(p, f+"/"):
				known = true
				out[p] = why
			}
		}
		if !known {
			out[p] = why
		}
	}
	return out
}

// listed bounds each list a why holds.
const listed = 10

func bounded(items []string) string {
	if len(items) <= listed {
		return strings.Join(items, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(items[:listed], ", "), len(items)-listed)
}

// notChecked is the why of a run that left files unread: the leaks it did find first, then each file and its reason.
func notChecked(found []wire.Finding, files map[string]string) string {
	var leaks, not []string
	for _, f := range found {
		leaks = append(leaks, fmt.Sprintf("%s:%d %s", f.Path, f.Line, f.Key))
	}
	for f, why := range files {
		not = append(not, fmt.Sprintf("%s (%s)", f, why))
	}
	slices.Sort(leaks)
	slices.Sort(not)
	why := "gitleaks did not read every file, so they are not checked: " + bounded(not)
	if len(leaks) > 0 {
		why = fmt.Sprintf("leaks were found (%d): %s; and %s", len(leaks), bounded(leaks), why)
	}
	return why
}
