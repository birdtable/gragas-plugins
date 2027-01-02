package main

import (
	_ "embed"
	"encoding/json"
	"strings"
)

const scriptName = "run.mjs"

// script is the run's start script. build writes the project's own lines into its one line that holds them, so the
// script and the config come from one reading of the project's file.
//
//go:embed run.mjs
var script string

const heldAt = "\nconst HELD = "

// started is the script with these lines.
func started(lines []ownLine) (string, error) {
	data, err := held(lines)
	if err != nil {
		return "", err
	}
	return strings.Replace(script, heldAt+"[]\n", heldAt+data+"\n", 1), nil
}

// isScript says whether text is the script as build writes it, whatever lines it holds.
func isScript(text string) bool {
	_, rest, found := strings.Cut(text, heldAt)
	data, _, ended := strings.Cut(rest, "\n")
	var lines []ownLine
	if !found || !ended || json.Unmarshal([]byte(data), &lines) != nil {
		return false
	}
	want, err := started(lines)
	return err == nil && text == want
}
