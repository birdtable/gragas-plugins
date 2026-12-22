package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/sarif"
)

// anchored is jscpd's report with each result's path whole. jscpd spells a file from its own folder and names that
// folder as the path's uriBaseId, which the SDK does not read: a clone in a subfolder would be at no fixture, or at
// one of the same name in the root. The message names the clone's second place the same short way, so that place is
// written whole there too, from the scratch folder. A report that is not of that shape is returned as it is.
func anchored(report []byte, scratchDir string) []byte {
	var log map[string]any
	d := json.NewDecoder(bytes.NewReader(report))
	d.UseNumber()
	if d.Decode(&log) != nil {
		return report
	}
	for _, run := range list(log["runs"]) {
		bases := member(run, "originalUriBaseIds")
		for _, result := range list(member(run, "results")) {
			for _, location := range list(member(result, "locations")) {
				whole(location, bases)
			}
			message, _ := member(result, "message").(map[string]any)
			text, _ := message["text"].(string)
			for _, related := range list(member(result, "relatedLocations")) {
				uri := whole(related, bases)
				if uri == "" {
					continue
				}
				line := member(member(member(related, "physicalLocation"), "region"), "startLine")
				text = renamed(text, fmt.Sprint(member(related, "id")), fmt.Sprintf("%s:%v", sarif.Path(uri, scratchDir), line))
			}
			if text != "" {
				message["text"] = text
			}
		}
	}
	out, err := json.Marshal(log)
	if err != nil {
		return report
	}
	return out
}

// whole writes a location's path whole, and returns it; "" where the location has no folder to add.
func whole(location, bases any) string {
	file, ok := member(member(location, "physicalLocation"), "artifactLocation").(map[string]any)
	if !ok {
		return ""
	}
	id, _ := file["uriBaseId"].(string)
	base, _ := member(member(bases, id), "uri").(string)
	uri, ok := file["uri"].(string)
	if !ok || base == "" {
		return ""
	}
	file["uri"] = base + uri
	return base + uri
}

// renamed is text with the name of its link "[name](id)" made name. A text with no such link is as it was.
func renamed(text, id, name string) string {
	end := strings.Index(text, "]("+id+")")
	if end < 0 {
		return text
	}
	start := strings.LastIndex(text[:end], "[")
	if start < 0 {
		return text
	}
	return text[:start+1] + name + text[end:]
}

func member(v any, key string) any {
	m, _ := v.(map[string]any)
	return m[key]
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}
