package main

import (
	"bytes"
	"encoding/json"
)

// anchored is jscpd's report with each result's path whole. jscpd spells a file from its own folder and names that
// folder as the path's uriBaseId, which the SDK does not read: a clone in a subfolder would be at no fixture, or at
// one of the same name in the root. A report that is not of that shape is returned as it is.
func anchored(report []byte) []byte {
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
				file, ok := member(member(location, "physicalLocation"), "artifactLocation").(map[string]any)
				if !ok {
					continue
				}
				id, _ := file["uriBaseId"].(string)
				base, _ := member(member(bases, id), "uri").(string)
				if uri, ok := file["uri"].(string); ok && base != "" {
					file["uri"] = base + uri
				}
			}
		}
	}
	whole, err := json.Marshal(log)
	if err != nil {
		return report
	}
	return whole
}

func member(v any, key string) any {
	m, _ := v.(map[string]any)
	return m[key]
}

func list(v any) []any {
	l, _ := v.([]any)
	return l
}
