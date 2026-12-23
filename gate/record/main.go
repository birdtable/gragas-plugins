// Command record writes the recordings and the cases of one new plugin bundle, for the plugin-record
// workflow that a record/<plugin> branch carries. The plugin is its folder's name, or record/<name>.
// It runs from the repository's top as `go run ./gate/record <plugin> <out folder>`.
//
// With --starts and plugins' names it records nothing either: it asks whether gragas itself starts each real
// tool (starts.go).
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
	if len(os.Args) > 2 && os.Args[1] == "--starts" {
		if err := starts(".", os.Args[2:]); err != nil {
			fmt.Fprintln(os.Stderr, "record:", err)
			os.Exit(1)
		}
		return
	}
	if len(os.Args) != 4 {
		fmt.Fprintln(os.Stderr, "record: usage: go run ./gate/record <plugin or tool> <out folder> <before, or empty>")
		os.Exit(2)
	}
	var err error
	if name, out, before := os.Args[1], os.Args[2], os.Args[3]; before != "" {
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
