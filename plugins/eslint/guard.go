package main

import (
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refuseUnsafeConfig refuses a request whose config names a path the SDK refuses as unsafe to place a file at
// (plugin.RefuseUnsafePath), or a legacy eslintrc file. The refusal names the path's pointer, so gragas can say which
// file of the project it was.
func refuseUnsafeConfig(config []wire.Config) error {
	for i, f := range config {
		if err := plugin.RefuseUnsafePath(i, f.Path); err != nil {
			return err
		}
		// ESLint 10 reads flat config only: a legacy .eslintrc file is not a config it would load.
		if strings.HasPrefix(path.Base(f.Path), ".eslintrc") {
			return plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "the config file %q is a legacy eslintrc, which ESLint 10 does not read: use eslint.config.js", f.Path)
		}
	}
	return nil
}
