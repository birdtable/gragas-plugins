package main

import _ "embed"

const scriptName = "run.mjs"

// script is the run's start script, the same for every project.
//
//go:embed run.mjs
var script string
