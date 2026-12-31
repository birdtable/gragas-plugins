package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A checker is code of a rulebook's own: the plugin object of a rule prefix that no package of the registry holds. An
// entry of such a rule says which package of the project holds it, and which folder of that package.

// checkerImport is the line that imports the checker registered under prefix, and the name it binds. The specifier is
// the checker's package and folder, which the SDK holds to safe names, and an ending that is this plugin's.
func checkerImport(prefix string, code wire.Checker) (line, ident string) {
	var b strings.Builder
	b.WriteString("checker_")
	for _, c := range []byte(prefix) {
		if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			b.WriteByte(c)
		} else {
			fmt.Fprintf(&b, "_%02x_", c)
		}
	}
	ident = b.String()
	return "import { plugin as " + ident + " } from " + quote(code.Package+"/"+code.Folder+"/dist/plugin/index.js") + ";\n", ident
}

// refuseCheckers refuses a checker that cannot be imported as written: one on a core rule or on a prefix of the
// registry, and two for one prefix.
func refuseCheckers(packages []packageEntries) error {
	seen := map[string]wire.Checker{}
	for i, pkg := range packages {
		for j, e := range pkg.Entries {
			if e.Checker == nil {
				continue
			}
			at := "/packages/" + strconv.Itoa(i) + "/entries/" + strconv.Itoa(j) + "/checker"
			prefix := prefixOf(e.Key)
			if _, held := registry[prefix]; held || prefix == "" || prefix == trialPrefix {
				return plugin.Refusedf(at, "the rule %q is of ESLint or of a package this plugin registers, so it takes no checker code", e.Key)
			}
			if first, ok := seen[prefix]; ok && first != *e.Checker {
				return plugin.Refusedf(at, "the rules of %q name two checkers, %s/%s and %s/%s: one prefix is one plugin", prefix, first.Package, first.Folder, e.Checker.Package, e.Checker.Folder)
			}
			seen[prefix] = *e.Checker
		}
	}
	return nil
}
