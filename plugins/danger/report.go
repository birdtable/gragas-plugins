package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// said is one line of Danger's report.
type said struct {
	Message string `json:"message"`
	File    string `json:"file"`
	Line    int    `json:"line"`
}

// findings reads the run of an example: its findings, or why it is not a run that judged the rules. rules are the
// ids that are on, and files the paths of the example. A rule begins its text with its id and a colon and names a
// file: Danger turns a rule file that threw into a fail too, which is no finding.
func findings(r *wire.Result, dir string, rules, files []string) ([]wire.Finding, string) {
	exit := -1
	if r.Exit != nil {
		exit = *r.Exit
	}
	if r.Cut != nil && *r.Cut {
		return nil, "Danger's report was cut short, so it is not the whole run"
	}
	var got struct {
		Fails    []said `json:"fails"`
		Warnings []said `json:"warnings"`
	}
	if r.Stdout == nil || json.Unmarshal([]byte(r.Stdout.Text()), &got) != nil || got.Fails == nil || got.Warnings == nil {
		why := fmt.Sprintf("Danger exited %d and printed no report", exit)
		if r.Stderr != nil {
			if line, _, _ := strings.Cut(strings.TrimSpace(r.Stderr.Text()), "\n"); line != "" {
				why += ": " + scratch.Text(line, dir)
			}
		}
		return nil, why
	}
	// With --failOnErrors the exit code says whether anything failed.
	if want := min(len(got.Fails), 1); exit != want {
		return nil, fmt.Sprintf("Danger exited %d with %d fails in its report", exit, len(got.Fails))
	}
	out := []wire.Finding{}
	for _, list := range []struct {
		said     []said
		severity wire.Severity
	}{{got.Fails, wire.SeverityError}, {got.Warnings, wire.SeverityWarning}} {
		for _, s := range list.said {
			id, _, colon := strings.Cut(s.Message, ": ")
			if !colon || !slices.Contains(rules, id) || !slices.Contains(files, s.File) {
				line, _, _ := strings.Cut(s.Message, "\n")
				return nil, "Danger reported what is no rule's finding in a file of the example: " + scratch.Text(line, dir)
			}
			out = append(out, wire.Finding{Key: id, Message: s.Message, Path: s.File, Line: s.Line, Severity: list.severity})
		}
	}
	return out, ""
}
