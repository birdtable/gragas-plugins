package main

import (
	"bytes"
	"regexp"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// waiver is the manifest's waive comment with an id after it. A bare gitleaks:allow hides nothing, and neither does
// the comment with no id.
var waiver = regexp.MustCompile(`gitleaks:allow gragas waiver[ \t]+[A-Za-z0-9]`)

// waived is whether the line a finding starts on, in the file as the run had it, holds a waiver. A file or a line
// that cannot be read holds none, so the finding stands.
func waived(files []wire.File, file string, line int) bool {
	for _, f := range files {
		if f.Path != file {
			continue
		}
		lines := bytes.Split(f.Data.Data, []byte("\n"))
		return line >= 1 && line <= len(lines) && waiver.Match(lines[line-1])
	}
	return false
}
