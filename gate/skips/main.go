// Command skips reads the `plugin test --json` document of a bundle and prints every check that was not run,
// with why. gate/plugins.sh builds and runs it; gate/plugins-plants.sh plants its cases.
//
// Usage: skips <bundle> <released: 0 or 1> <document>
//
// Exit 0: each check that was not run is listed, if there is one. Exit 1: C23 was not run on a bundle RELEASES
// does not record: C23 stops at the first preset it cannot read back, so a new version would go out with presets
// nobody compared. Exit 2: the document cannot be read or holds no check, so what was skipped is not known.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

type check struct {
	N      int      `json:"n"`
	Name   string   `json:"name"`
	Status string   `json:"status"`
	What   []string `json:"what"`
}

const roundTrip = 23

func main() {
	if len(os.Args) != 4 || (os.Args[2] != "0" && os.Args[2] != "1") {
		fmt.Println("plugins: usage: skips <bundle> <released: 0 or 1> <document>")
		os.Exit(2)
	}
	ref, released := os.Args[1], os.Args[2] == "1"
	var doc struct {
		Checks []check `json:"checks"`
	}
	b, err := os.ReadFile(os.Args[3])
	if err == nil {
		err = json.Unmarshal(b, &doc)
	}
	if err == nil && len(doc.Checks) == 0 {
		err = errors.New("the document holds no check")
	}
	if err != nil {
		fmt.Printf("plugins: %s: the checks that were not run could not be read: %v\n", ref, err)
		os.Exit(2)
	}
	red := false
	for _, c := range doc.Checks {
		if c.Status != "not run" {
			continue
		}
		fmt.Printf("plugins: %s: C%d (%s) was not run: %s\n", ref, c.N, c.Name, strings.Join(c.What, "; "))
		red = red || (c.N == roundTrip && !released)
	}
	if red {
		fmt.Printf("plugins: %s: C%d was not run and RELEASES does not record this version: a new version is released with every preset read back\n", ref, roundTrip)
		os.Exit(1)
	}
}
