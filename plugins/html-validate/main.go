// Command html-validate is the html-validate plugin of plugin contract 3: one entry for each rule of the printed
// config. Built for wasip1 it is plugins/html-validate/<version>/plugin.wasm.
package main

import (
	"fmt"
	"os"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// toolVersions is manifest.json's tool_versions.
const toolVersions = ">=11.29.0 <12.0.0"

// New is the plugin: html-validate, behind the guard of the tool version range.
func New() (plugin.Plugin, error) {
	return declarative.Guard(HTMLValidate{}, "html-validate", toolVersions)
}

func main() {
	p, err := New()
	if err != nil {
		fmt.Fprintln(os.Stderr, "html-validate: the tool version range is refused:", err)
		os.Exit(2)
	}
	plugin.Serve(p)
}
