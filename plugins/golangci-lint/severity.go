package main

import (
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// golangci-lint refuses a file that holds severity.rules and no severity.default, so the preset always has one
// (paths.go). It is error, the level a report prints a finding at where the file has no severity block; a linter that
// sets a level of its own, as revive does, is held to error too.
const defaultSeverity = "error"

// severity refuses what the project's file does to the severity of the rulebook's linters: a default that is not error, a
// block that is no mapping, which would take the rulebook's away, and a row that could lower one.
func (l *lists) severity(preset, theirs *yaml.Node) {
	if now := valueAt(theirs, []string{"severity"}); now != nil && now.Kind != yaml.MappingNode && valueAt(preset, []string{"severity"}) != nil {
		l.lost = append(l.lost, "severity is no mapping, and would take out the rulebook's severity block")
		return
	}
	if now := valueAt(theirs, []string{"severity", "default"}); now != nil && (now.Tag != "!!str" || now.Value != defaultSeverity) {
		l.lost = append(l.lost, fmt.Sprintf("severity.default is %q in the rulebook's file, and the project's file writes it as %s", defaultSeverity, text(now)))
	}
	l.lowered(preset, theirs)
}

// lowered refuses a row the project adds that could lower a finding of the rulebook's linters. The first row that matches
// wins, and a linter at error has no row of the rulebook's, so an added row names linters, none of them the rulebook's.
func (l *lists) lowered(preset, theirs *yaml.Node) {
	f, err := fold(preset)
	if err != nil {
		return
	}
	rulebook := rulebookLinters(preset, f)
	for _, row := range l.added(preset, theirs, "severity.rules") {
		var named *yaml.Node
		if row.Kind == yaml.MappingNode {
			named = valueAt(row, []string{"linters"})
		}
		if named == nil || named.Kind != yaml.SequenceNode || len(named.Content) == 0 {
			l.lost = append(l.lost, "severity.rules holds a row that names no list of linters, and so may hold for the rulebook's: "+text(row))
			continue
		}
		for _, n := range named.Content {
			if slices.ContainsFunc(rulebook, func(r string) bool { return strings.EqualFold(r, linterName(n.Value)) }) {
				l.lost = append(l.lost, fmt.Sprintf("severity.rules changes the severity of %s, which the rulebook has on: %s", linterName(n.Value), text(row)))
			}
		}
	}
}
