package main

import (
	_ "embed"
	"strings"
)

// defaultsText is the ids of the default config's rules, one a line, in its order, under a comment that names the file.
//
//go:embed default-rules.txt
var defaultsText string

// defaultRules is the ids of gitleaks's default rules: what a config with useDefault, or no config, gives the tool.
func defaultRules() []string {
	var out []string
	for _, line := range strings.Split(defaultsText, "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}
