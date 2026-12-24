package main

import (
	_ "embed"
	"strings"
)

// defaultsDigest is the sha256 of the file default-rules.txt is read from: config/gitleaks.toml of gitleaks 8.30.1,
// which the tool compiles in as its default config (config.DefaultConfig). TestDefaultRules holds the digest to that
// file and the list to its rules, and writes the list with -update; the list is never written by hand.
const defaultsDigest = "e163e53b9e7e8a8511e77271e2b323ed057759542a6d988258afe3a1fa329caf"

// defaultsText is the ids of the default config's rules, one a line, in its order, under a comment that names the file.
//
//go:embed default-rules.txt
var defaultsText string

// defaultSetKey is the one entry for the whole default set: on where the config read takes gitleaks's default rules and
// switches none out. readConfig refuses a config without useDefault, and readRule one that writes a default id anew, so
// disabledRules is what is left to look at. No rule of a project's takes the name.
const defaultSetKey = "default-set"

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
