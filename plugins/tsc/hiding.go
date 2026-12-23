package main

import (
	"encoding/json"
	"slices"
	"strings"
)

// hiding are the compiler options a preset may not set: each turns a check off or writes a file. A run takes them back
// on its command line, which wins over the config and every base.
var hiding = []string{"composite", "generateCpuProfile", "generateTrace", "listFilesOnly", "noCheck", "tsBuildInfoFile"}

// hides says whether the option key, set to value, is one of names and set: false and null leave it unset.
func hides(names []string, key string, value json.RawMessage) bool {
	if v := strings.TrimSpace(string(value)); v == "false" || v == "null" {
		return false
	}
	return slices.ContainsFunc(names, func(h string) bool { return strings.EqualFold(h, key) })
}
