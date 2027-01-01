// Command record writes the recordings and the cases of one new plugin bundle, for the plugin-record
// workflow that a record/<plugin> branch carries. The plugin is its folder's name, or record/<name>.
// It runs from the repository's top as `go run ./gate/record <plugin> <out folder>`.
//
// With behind as the first argument it records nothing for the tree: behind.go.
//
// With a third argument, a time, it records nothing: the first names a folder of tools/, and it writes that
// folder's npm lock as the registry stood at that time (lock.go).
//
// What it runs is fixed here. A bundle's testdata/record.json holds only the reading calls (op, config
// files, fixtures), each a file below the bundle's testdata/record/, so a branch chooses no command line.
// The tool is the one a pin of the repository names, a row of tools.yaml, an npm lock in tools/<tool>/ or
// tools/<tool>.mod with its sum, never the newest; the gragas is gate/pins.conf's.
package main

import (
	"fmt"
	"os"
	"strings"
	"time"
)

func main() {
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "record: usage: go run ./gate/record <plugin or tool> <out folder> <before, or empty>, or behind or version <plugin> <out folder>")
		os.Exit(2)
	}
	var err error
	if os.Args[1] == "behind" {
		// gate/record behind <plugin> <out folder>: the recorded calls with and without the network block.
		err = behind(".", os.Args[2], os.Args[3])
	} else if os.Args[1] == "version" {
		// gate/record version <plugin> <out folder>: gragas asks the plugin's tool its version.
		err = askVersion(".", os.Args[2], os.Args[3])
	} else if name, out, before := os.Args[1], os.Args[2], os.Args[3]; before != "" {
		err = writeLock(".", name, before, out, time.Now(), npm)
	} else {
		// A push to record/<plugin> passes the branch's name; readPlan checks what is left against the folders.
		err = record(".", strings.TrimPrefix(name, "record/"), out)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "record:", err)
		os.Exit(1)
	}
}
