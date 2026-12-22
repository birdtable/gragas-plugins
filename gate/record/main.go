// Command record writes the recordings and the cases of one new plugin bundle, for the plugin-record
// workflow. It runs from the repository's top as `go run ./gate/record <plugin> <out folder>`.
//
// What it runs is fixed here. A bundle's testdata/record.json holds only the reading calls (op, config
// files, fixtures), each a file below the bundle's testdata/record/, so a branch chooses no command line.
// The tool is the one a pin of the repository names, a row of tools.yaml or tools/<tool>.mod with its
// sum, never the newest; the gragas is gate/pins.conf's.
package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) != 3 {
		fmt.Fprintln(os.Stderr, "record: usage: go run ./gate/record <plugin> <out folder>")
		os.Exit(2)
	}
	if err := record(".", os.Args[1], os.Args[2]); err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}
