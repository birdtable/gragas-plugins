package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	yaml "go.yaml.in/yaml/v3"
)

// document is one side of an example file: its bytes, and the lines of the file before them.
type document struct {
	text   string
	offset int
}

// marker is whether a line is a YAML document marker: --- at column 0, alone or followed by a comment.
func marker(line string) bool {
	rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r\n"), "---")
	if !ok {
		return false
	}
	after := strings.TrimLeft(rest, " \t")
	return rest == "" || after == "" || (after != rest && after[0] == '#')
}

// split cuts an example file at its document markers. A marker on the first line opens the first document and cuts
// nothing.
func split(text string) []document {
	lines := strings.SplitAfter(strings.TrimPrefix(text, "\ufeff"), "\n")
	start := 0
	if marker(lines[0]) {
		start = 1
	}
	var out []document
	for i := start; i < len(lines); i++ {
		if marker(lines[i]) {
			out = append(out, document{strings.Join(lines[start:i], ""), start})
			start = i + 1
		}
	}
	return append(out, document{strings.Join(lines[start:], ""), start})
}

// fault is why one side is no API description to compare, "" when it is one: an empty side compares clean and proves
// nothing.
func fault(side, text string) string {
	dec := yaml.NewDecoder(strings.NewReader(text))
	var doc map[string]any
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return fmt.Sprintf("the %s is not one YAML mapping", side)
	}
	var more any
	if err := dec.Decode(&more); !errors.Is(err, io.EOF) {
		return fmt.Sprintf("the %s holds more than one YAML document", side)
	}
	if _, ok := doc["openapi"]; !ok {
		return fmt.Sprintf("the %s holds no openapi key", side)
	}
	paths, _ := doc["paths"].(map[string]any)
	for p, item := range paths {
		if strings.HasPrefix(p, "/") && operates(item) {
			return ""
		}
	}
	return fmt.Sprintf("the %s holds no path with an operation", side)
}

// operates is whether a path item has an operation, or a $ref that may give it one.
func operates(item any) bool {
	m, _ := item.(map[string]any)
	for _, k := range []string{"get", "put", "post", "delete", "options", "head", "patch", "trace", "query", "$ref"} {
		if _, ok := m[k]; ok {
			return true
		}
	}
	return false
}
