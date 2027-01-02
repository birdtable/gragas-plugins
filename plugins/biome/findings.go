package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// report is what Biome's json reporter prints, as far as it is read. A member the run needs is a pointer, so one that
// is not there does not read as zero.
type report struct {
	Summary *struct {
		Skipped *int `json:"skipped"`
	} `json:"summary"`
	Diagnostics *[]diagnostic `json:"diagnostics"`
}

type diagnostic struct {
	Category string `json:"category"`
	Severity string `json:"severity"`
	Message  string `json:"message"`
	Location struct {
		Path  string `json:"path"`
		Start struct {
			Line   int `json:"line"`
			Column int `json:"column"`
		} `json:"start"`
	} `json:"location"`
}

var severities = map[string]wire.Severity{
	"fatal": wire.SeverityError, "error": wire.SeverityError, "warning": wire.SeverityWarning,
	"information": wire.SeverityInfo, "info": wire.SeverityInfo, "hint": wire.SeverityInfo,
}

// Findings reads the report of the run. A finding is a lint rule's, under its group and name, or a suppression
// comment's. Anything else the run says, a file that does not parse or was not read among it, is a run that did not
// happen: Biome exits 0 over a file it could not read.
func (Biome) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	no := func(format string, args ...any) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: fmt.Sprintf(format, args...), Findings: []wire.Finding{}}, nil
	}
	var run *wire.Result
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			run = &req.Have[i]
		}
	}
	if run == nil || run.Exit == nil || run.Stdout == nil || run.Cut != nil && *run.Cut {
		return no("there is no whole output of a Biome run")
	}
	var got report
	if err := json.Unmarshal(run.Stdout.Raw(), &got); err != nil || got.Summary == nil || got.Summary.Skipped == nil || got.Diagnostics == nil {
		var said []byte
		if run.Stderr != nil {
			said = run.Stderr.Raw()
		}
		return no("biome exited %d and printed no report that can be read: %s", *run.Exit, cutAt(strings.ToValidUTF8(string(said), "\uFFFD"), textLimit))
	}
	if *got.Summary.Skipped != 0 {
		return no("biome skipped %d files, so not every file was linted", *got.Summary.Skipped)
	}
	out := wire.FindingsResponse{Ran: true, Findings: []wire.Finding{}}
	for _, d := range *got.Diagnostics {
		key, lint := strings.CutPrefix(d.Category, "lint/")
		severity, known := severities[d.Severity]
		if !known || !lint && !strings.HasPrefix(d.Category, "suppressions/") || !keyed.MatchString(key) {
			return no("biome answered %q on %q, which is no rule's finding: %s", d.Category, d.Location.Path, cutAt(d.Message, textLimit))
		}
		at := strings.TrimPrefix(scratch.Path(strings.ReplaceAll(d.Location.Path, `\`, "/"), strings.ReplaceAll(req.Scratch, `\`, "/")), "./")
		if !slices.Contains(req.Fixtures, at) {
			return no("biome named %q, which is none of the files the run names", d.Location.Path)
		}
		out.Findings = append(out.Findings, wire.Finding{
			Key: key, Message: d.Message, Path: at, Line: d.Location.Start.Line, Column: d.Location.Start.Column, Severity: severity,
		})
	}
	if *run.Exit != 0 && (*run.Exit != 1 || len(out.Findings) == 0) {
		return no("biome exited %d and no finding was read from its report, so it did not run", *run.Exit)
	}
	slices.SortStableFunc(out.Findings, func(a, b wire.Finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column),
			cmp.Compare(a.Key, b.Key), cmp.Compare(a.Message, b.Message))
	})
	return out, nil
}
