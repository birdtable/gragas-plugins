package main

// A plugin whose tool no run has had gragas ask its version as its manifest stands now: it has no record.json, or its
// tool's floor has moved since a run. The job installs the tool and the bundle, and has gragas's dry run of plugin record ask the
// version alone. gragas refuses there a program whose version it cannot read or that the plugin does not take.

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/birdtable/go-files/confine"
)

// asked are the plugins whose version is asked alone, each with its bundle's version, the folder of its
// package below node_modules and the version of it. No other such plugin has a tool the tree pins.
var asked = map[string]struct{ bundle, locked, tool string }{
	"knip":              {"4.0.0", "node_modules/knip", "6.56.0"},
	"markdownlint-cli2": {"4.0.1", "node_modules/markdownlint-cli2", "0.24.0"},
}

// versionPlan is the plan of a plugin whose tool's version is asked alone, its tool held to the lock.
func versionPlan(root, plugin string) (plan, error) {
	a, ok := asked[plugin]
	if !ok {
		return plan{}, fmt.Errorf("%w %s: its version is not asked", errNoPin, plugin)
	}
	p := plan{Name: plugin, Version: a.bundle, Bundle: "plugins/" + plugin + "/" + a.bundle,
		Calls: calls{Tool: plugin, Version: a.tool}}
	var err error
	p.Pin, err = readPin(root, plugin, a.tool, a.locked)
	return p, err
}

// askVersion has gragas ask the tool of plugin its version and writes to out what came of it. It approves the
// plugin, so it runs on a GitHub-hosted runner alone.
func askVersion(dir, plugin, out string) error {
	if err := hosted(); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	p, err := versionPlan(root, plugin)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "plugin-version-")
	if err != nil {
		return err
	}
	defer func() { _ = remove(tmp) }()
	if tmp, err = confine.Final(tmp); err != nil {
		return err
	}
	bin, base := filepath.Join(tmp, "bin"), filepath.Join(tmp, "base")
	work, state := filepath.Join(base, "work"), filepath.Join(base, "state")
	installed := filepath.Join(base, "bundle", p.Name, p.Version)
	for _, d := range []string{bin, work, state} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return err
		}
	}
	tool, err := install(root, bin, p)
	if err != nil {
		return err
	}
	gragas, err := buildGragas(root, bin)
	if err != nil {
		return err
	}
	bundle := filepath.Join(root, filepath.FromSlash(p.Bundle))
	if err := copyBundle(bundle, installed, nil); err != nil {
		return err
	}
	env, err := setUp(root, base, work, state, bundle, installed, p, tool, gragas)
	if err != nil {
		return err
	}
	const probe = "probe.md"
	if err := os.WriteFile(filepath.Join(work, probe), []byte("# probe\n"), 0o600); err != nil {
		return err
	}
	printed, refused := previewed(run(work, env, gragas, recordArgs(installed, call{Op: "findings", Fixtures: []string{probe}})...))
	fmt.Print(printed)
	verdict := "read"
	if refused != nil {
		verdict = "not read, see the log"
	}
	table := fmt.Sprintf("| %s %s | gragas asked %s its version |\n|---|---|\n| %s | %s |\n", p.Name, p.Version, p.Calls.Tool, p.Calls.Version, verdict)
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}
	return errors.Join(refused, os.WriteFile(filepath.Join(out, "behind.md"), []byte(table), 0o600))
}
