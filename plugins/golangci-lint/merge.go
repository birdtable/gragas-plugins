package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

// mergeFile is the one file a build places, the adapter's preset path.
const mergeFile = ".golangci.yml"

// lineBreaks are characters that JSON takes as text and a YAML reader may take as a line break: golangci-lint reads
// .golangci.yml as YAML, and would read another value than the one written, so a file that holds one is not laid.
const (
	lineBreaks   = "\u0085\u2028\u2029"
	lineBreakWhy = "the character U+0085, U+2028 or U+2029, which golangci-lint may read in .golangci.yml as a line break: take it out"
)

// breaksLine reports whether a key or a string of the JSON text holds one of lineBreaks, written as it is or escaped.
// A text that cannot be read to its end is reported too, since what is not read is not looked at.
func breaksLine(text []byte) bool {
	d := json.NewDecoder(bytes.NewReader(text))
	// A number stays as written: one too large for a float is JSON and would end the reading.
	d.UseNumber()
	for {
		t, err := d.Token()
		if err != nil {
			return !errors.Is(err, io.EOF)
		}
		if s, ok := t.(string); ok && strings.ContainsAny(s, lineBreaks) {
			return true
		}
	}
}
