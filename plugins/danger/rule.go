package main

import _ "embed"

// The rule file is taken from here and nowhere else. It is a test copy: the rulebook's own file replaces it.
//
//go:embed testdata/rule/dangerfile.js
var ruleFile []byte

// rulePath is where a run of an example places the rule file. Danger leaves a file below node_modules as it is, and
// compiles any other with the project's Babel or TypeScript settings.
const rulePath = "node_modules/gragas-danger/dangerfile.js"

// ruleIDs are the rules the rule file has.
var ruleIDs = []string{"supply.bumps.1"}
