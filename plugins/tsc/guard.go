package main

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refuseUnsafeConfig refuses a request whose config names a path the SDK refuses as unsafe to place a file at
// (plugin.RefuseUnsafePath), or a file that is not JSON. The refusal names the path's pointer, so gragas can say which
// file of the project it was.
func refuseUnsafeConfig(config []wire.Config) error {
	for i, f := range config {
		if err := plugin.RefuseUnsafePath(i, f.Path); err != nil {
			return err
		}
		// tsc reads a project from a JSON file: a config file of another kind is not one it can read.
		if !strings.HasSuffix(f.Path, ".json") {
			return plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "the config file %q is not JSON: tsc reads a tsconfig.json", f.Path)
		}
	}
	return nil
}
