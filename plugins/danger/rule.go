package main

import _ "embed"

// The rule file is taken from here and nowhere else. It is a test copy: the rulebook's own file replaces it.
//
//go:embed testdata/rule/dangerfile.js
var ruleFile []byte

// rulePath is where a run of an example places the rule file, in a folder of the plugin's own. Not below node_modules,
// which gragas links into a run from the project. Outside it Danger 14.2.2 gives a .js file to Babel where Babel is
// installed, with the settings found in the run's folder, and an example's folder holds the example file alone.
const (
	ruleFolder = "gragas-danger"
	rulePath   = ruleFolder + "/dangerfile.js"
)

// ruleIDs are the rules the rule file has.
var ruleIDs = []string{"supply.bumps.1"}
