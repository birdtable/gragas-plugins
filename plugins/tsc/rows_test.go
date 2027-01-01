package main

// The tests under _npm import confine and the testkit, and go mod tidy does not read a folder whose name starts
// with _. These imports keep what they need in go.mod, which gate/oscode.sh loads that folder with, the workspace off.
import (
	_ "github.com/birdtable/go-files/confine"
	_ "github.com/birdtable/go-testkit"
)
