package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"
)

// call is one `gragas plugin record` run of a bundle.
type call struct {
	Op       string   `json:"op"`
	Config   []string `json:"config"`
	Fixtures []string `json:"fixtures"`
	Case     int      `json:"case"` // the case's number; none takes the next free one
	// Folder is a folder below testdata/record/ whose files lie at the project's root for this call alone.
	Folder string `json:"folder"`
}

// calls is a bundle's testdata/record.json.
type calls struct {
	Tool    string `json:"tool"`
	Version string `json:"version"`
	Calls   []call `json:"calls"`
}

// pin is where the pinned tool comes from: a row of tools.yaml, the npm lock of tools/<tool>/, or the main
// package of tools/<tool>.mod.
type pin struct {
	Row     bool
	Npm     bool
	Package string
}

// plan is one run, checked whole before anything is installed or run.
type plan struct {
	Name    string
	Version string
	Bundle  string // plugins/<name>/<version>, with slashes
	Calls   calls
	Inputs  []string            // the files below testdata/record/, with slashes
	Folders map[string][]string // the inputs of the folders calls name, by their names from them
	Pin     pin
	Flags   []string // of the build from tools/<tool>.mod
}

var (
	toolName    = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	toolVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+$`)
	majorSuffix = regexp.MustCompile(`/v([2-9]|[1-9][0-9]+)$`)
)

// readPlan checks the plugin's name against the folders of the tree before anything uses it, then finds
// its one bundle that holds testdata/record.json, and checks the calls, the inputs and the tool's pin.
func readPlan(root, plugin string) (plan, error) {
	var p plan
	entries, err := os.ReadDir(filepath.Join(root, "plugins"))
	if err != nil {
		return p, err
	}
	if !slices.ContainsFunc(entries, func(e fs.DirEntry) bool { return e.IsDir() && e.Name() == plugin }) {
		return p, fmt.Errorf("%q is no folder under plugins/", plugin)
	}
	p.Name = plugin
	versions, err := os.ReadDir(filepath.Join(root, "plugins", plugin))
	if err != nil {
		return p, err
	}
	var passed error // why a released bundle was passed over
	for _, v := range versions {
		file := filepath.Join(root, "plugins", plugin, v.Name(), "testdata", "record.json")
		if _, err := os.Lstat(file); !v.IsDir() || err != nil {
			continue
		}
		// A released bundle keeps its record.json, so it is passed over: the one to record is not released.
		if err := released(root, plugin+"/v"+v.Name()); errors.Is(err, errReleased) {
			passed = err
			continue
		} else if err != nil {
			return p, err
		}
		if p.Version != "" {
			return p, fmt.Errorf("plugins/%s holds testdata/record.json in %s and in %s: one bundle at a time", plugin, p.Version, v.Name())
		}
		p.Version = v.Name()
	}
	if p.Version == "" {
		if passed != nil {
			return p, passed
		}
		return p, fmt.Errorf("plugins/%s has no <version>/testdata/record.json", plugin)
	}
	p.Bundle = path.Join("plugins", plugin, p.Version)
	if err := noLink(filepath.Join(root, filepath.FromSlash(p.Bundle))); err != nil {
		return p, err
	}
	var locked string
	if p.Calls, locked, err = readCalls(root, p.Bundle); err != nil {
		return p, err
	}
	inputs, err := readInputs(filepath.Join(root, filepath.FromSlash(p.Bundle), "testdata", "record"))
	if err != nil {
		return p, err
	}
	if p.Inputs, p.Folders, err = byFolder(inputs, p.Calls.Calls); err != nil {
		return p, err
	}
	for _, c := range p.Calls.Calls {
		for _, f := range slices.Concat(c.Config, c.Fixtures) {
			// An input is a file the walk found, so an absolute path, a "..", and a name outside the
			// folder match none; a leading "-" would be read as a flag.
			if !slices.Contains(p.Inputs, f) && !slices.Contains(p.Folders[c.Folder], f) || strings.HasPrefix(f, "-") {
				return p, fmt.Errorf("record.json names %q, which is no file of testdata/record/", f)
			}
		}
	}
	if p.Pin, err = readPin(root, p.Calls.Tool, p.Calls.Version, locked); err != nil {
		return p, err
	}
	if p.Pin.Package != "" {
		manifest, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(p.Bundle), "plugin.json"))
		if err != nil {
			return p, err
		}
		if p.Flags, err = buildFlags(manifest, p.Pin.Package, p.Calls.Version); err != nil {
			return p, err
		}
	}
	// A plugin's tool_test.go runs the real tool, which the job places from its row before the tests.
	if !p.Pin.Row {
		if _, err := os.Lstat(filepath.Join(root, "plugins", p.Name, "tool_test.go")); !errors.Is(err, fs.ErrNotExist) {
			return p, fmt.Errorf("plugins/%s has a tool_test.go, which runs a tool of a tools.yaml row, and %s has none (%v)", p.Name, p.Calls.Tool, err)
		}
	}
	if p.Pin.Npm {
		for _, f := range slices.Concat(p.Inputs, slices.Concat(slices.Collect(maps.Values(p.Folders))...)) {
			// The inputs are written after npm ci, so a package.json among them is a fixture like any other.
			// What was installed stays, and no lock or registry of a branch's stands where a later npm would
			// read it.
			if top, _, _ := strings.Cut(f, "/"); top == "node_modules" || slices.Contains([]string{"package-lock.json", "npm-shrinkwrap.json", ".npmrc"}, top) {
				return p, fmt.Errorf("testdata/record/%s would stand where the pinned install does", f)
			}
		}
	}
	return p, nil
}

// folderName is one plain folder name: no slash, so no absolute path and no "..", and no leading "-" or ".".
var folderName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]*$`)

// byFolder parts the inputs: those of the folders the calls name, by their names from their folder, and the
// rest, which lie in the project for every call. A file of a folder that would land on one of the rest, or on
// the job's settings, is refused.
func byFolder(inputs []string, all []call) (rest []string, folders map[string][]string, _ error) {
	folders = map[string][]string{}
	for _, c := range all {
		if c.Folder == "" {
			continue
		}
		if !folderName.MatchString(c.Folder) {
			return nil, nil, fmt.Errorf("record.json's folder %q is not one plain folder name", c.Folder)
		}
		folders[c.Folder] = nil
	}
	for _, f := range inputs {
		top, name, below := strings.Cut(f, "/")
		if _, named := folders[top]; named && below {
			folders[top] = append(folders[top], name)
		} else {
			rest = append(rest, f)
		}
	}
	for folder, names := range folders {
		if len(names) == 0 {
			return nil, nil, fmt.Errorf("record.json names the folder %q, and testdata/record/ has no file below it", folder)
		}
		for _, name := range names {
			for _, other := range append(rest, "settings.json") {
				if lands(name, other) {
					return nil, nil, fmt.Errorf("testdata/record/%s/%s would land on %s", folder, name, other)
				}
			}
		}
	}
	return rest, folders, nil
}

// lands is whether two files cannot both lie in one folder: one name, in any case, or one a folder of the other.
func lands(a, b string) bool {
	a, b = strings.ToLower(a), strings.ToLower(b)
	return a == b || strings.HasPrefix(a, b+"/") || strings.HasPrefix(b, a+"/")
}

var errReleased = errors.New("is released")

// released refuses a bundle RELEASES names: a released bundle never changes.
func released(root, tag string) error {
	b, err := os.ReadFile(filepath.Join(root, "RELEASES"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for line := range strings.Lines(string(b)) {
		if f := strings.Fields(line); len(f) > 0 && f[0] == tag {
			return fmt.Errorf("%s %w (RELEASES), and a released bundle never changes", tag, errReleased)
		}
	}
	return nil
}

// noLink refuses a symlink anywhere in the folder, the folder itself included.
func noLink(dir string) error {
	return filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&fs.ModeSymlink != 0 {
			return fmt.Errorf("%s is a symlink", p)
		}
		return nil
	})
}

// readCalls reads record.json strictly and holds it to the bundle's manifest. locked is the folder below
// node_modules/ that the manifest's program of the tool lies in, as a lock names its package; it is empty
// when the manifest names none.
func readCalls(root, bundle string) (c calls, locked string, _ error) {
	dir := filepath.Join(root, filepath.FromSlash(bundle))
	b, err := os.ReadFile(filepath.Join(dir, "testdata", "record.json"))
	if err != nil {
		return c, "", err
	}
	d := json.NewDecoder(bytes.NewReader(b))
	d.DisallowUnknownFields()
	if err := d.Decode(&c); err != nil {
		return c, "", fmt.Errorf("record.json: %w", err)
	}
	if d.More() {
		return c, "", errors.New("record.json holds more than one value")
	}
	var manifest struct {
		Tool     string `json:"tool"`
		Programs []struct {
			ID       string `json:"id"`
			Manifest string `json:"manifest"`
		} `json:"programs"`
	}
	m, err := os.ReadFile(filepath.Join(dir, "plugin.json"))
	if err != nil {
		return c, "", err
	}
	if err := json.Unmarshal(m, &manifest); err != nil {
		return c, "", fmt.Errorf("plugin.json: %w", err)
	}
	if !toolName.MatchString(c.Tool) || c.Tool != manifest.Tool {
		return c, "", fmt.Errorf("record.json's tool %q is not the manifest's %q", c.Tool, manifest.Tool)
	}
	if !toolVersion.MatchString(c.Version) {
		return c, "", fmt.Errorf("record.json's version %q is not a release's three numbers", c.Version)
	}
	if len(c.Calls) == 0 {
		return c, "", errors.New("record.json names no call")
	}
	for _, one := range c.Calls {
		if one.Op != "entries" && one.Op != "findings" {
			return c, "", fmt.Errorf("record.json's op %q is not entries or findings", one.Op)
		}
		if one.Case < 0 || one.Case > 999 {
			return c, "", fmt.Errorf("record.json's case %d is not from 1 to 999", one.Case)
		}
	}
	for _, one := range manifest.Programs {
		if dir, ok := strings.CutSuffix(one.Manifest, "/package.json"); ok && one.ID == c.Tool && strings.HasPrefix(dir, "node_modules/") {
			locked = dir
		}
	}
	return c, locked, nil
}

// planted is the suffix an input carries in the tree when its own name would be read by the repo's
// checks: a go.mod is a module of the workspace wherever it lies. The project gets it without the suffix.
const planted = ".planted"

// readInputs lists the regular files below dir, by their paths from it and by the names the project
// gets; anything else is refused.
func readInputs(dir string) ([]string, error) {
	var out []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		switch {
		case errors.Is(err, fs.ErrNotExist) && p == dir:
			return nil
		case err != nil:
			return err
		case d.IsDir():
			return nil
		case !d.Type().IsRegular():
			return fmt.Errorf("%s is not a regular file", p)
		}
		rel, err := filepath.Rel(dir, p)
		name := strings.TrimSuffix(filepath.ToSlash(rel), planted)
		if slices.Contains(out, name) {
			return fmt.Errorf("%s is there twice, with and without %s", name, planted)
		}
		out = append(out, name)
		return err
	})
	return out, err
}

// readPin is the tool's pin at the version asked. A tools.yaml row holds the archive's and the program's
// sha256; tools/<tool>/package-lock.json holds each npm package's digest; tools/<tool>.mod holds the module's version and tools/<tool>.sum its digests. No pin, or a
// pin of another version, is refused by name.
func readPin(root, tool, version, locked string) (pin, error) {
	b, err := os.ReadFile(filepath.Join(root, "tools.yaml"))
	if err != nil {
		return pin{}, err
	}
	var rows struct {
		Tools []struct {
			ID      string `yaml:"id"`
			Version string `yaml:"version"`
		} `yaml:"tools"`
	}
	if err := yaml.Unmarshal(b, &rows); err != nil {
		return pin{}, fmt.Errorf("tools.yaml: %w", err)
	}
	for _, r := range rows.Tools {
		if r.ID != tool {
			continue
		}
		if r.Version != version {
			return pin{}, fmt.Errorf("tools.yaml pins %s %s, and record.json asks %s", tool, r.Version, version)
		}
		return pin{Row: true}, nil
	}
	lock, err := os.ReadFile(filepath.Join(root, "tools", tool, "package-lock.json"))
	if err == nil {
		return npmPin(lock, locked, tool, version)
	}
	if !errors.Is(err, fs.ErrNotExist) {
		return pin{}, err
	}
	mod, err := os.ReadFile(filepath.Join(root, "tools", tool+".mod"))
	if errors.Is(err, fs.ErrNotExist) {
		return pin{}, fmt.Errorf("%w %s: no row of tools.yaml, no tools/%s/package-lock.json and no tools/%s.mod", errNoPin, tool, tool, tool)
	}
	if err != nil {
		return pin{}, err
	}
	return modPin(string(mod), tool, version)
}

// errNoPin is that the tree pins no program of the tool.
var errNoPin = errors.New("no pin of")

// registry is where every package of a lock comes from.
const registry = "https://registry.npmjs.org/"

// npmPin holds tools/<tool>/package-lock.json to what npm ci can check: every package from the registry
// with its digest, no link to a folder, and the package in locked at the version asked. A tool's name is not
// its package's (spectral is @stoplight/spectral-cli), so the folder comes from the bundle's manifest.
func npmPin(lock []byte, locked, tool, version string) (pin, error) {
	var l struct {
		Version  int `json:"lockfileVersion"`
		Packages map[string]struct {
			Version   string `json:"version"`
			Resolved  string `json:"resolved"`
			Integrity string `json:"integrity"`
			Link      bool   `json:"link"`
		} `json:"packages"`
	}
	file := "tools/" + tool + "/package-lock.json"
	if err := json.Unmarshal(lock, &l); err != nil {
		return pin{}, fmt.Errorf("%s: %w", file, err)
	}
	if l.Version != 3 {
		return pin{}, fmt.Errorf("%s has lockfileVersion %d, not 3", file, l.Version)
	}
	for name, p := range l.Packages {
		if name != "" && (p.Link || !strings.HasPrefix(p.Resolved, registry) || !strings.HasPrefix(p.Integrity, "sha512-")) {
			return pin{}, fmt.Errorf("%s: %s is not a package of %s with a sha512 integrity", file, name, registry)
		}
	}
	if locked == "" {
		return pin{}, fmt.Errorf("plugin.json names no program %s with its package.json below node_modules/, so %s cannot be held to a version", tool, file)
	}
	if got := l.Packages[locked].Version; got != version {
		return pin{}, fmt.Errorf("%s pins %s %q, and record.json asks %s", file, locked, got, version)
	}
	return pin{Npm: true}, nil
}

// modPin reads tools/<tool>.mod: its one tool line names the main package, and the require of the module
// that holds it names the version.
func modPin(mod, tool, version string) (pin, error) {
	var pkgs []string
	required := map[string]string{}
	for line := range strings.Lines(mod) {
		f := strings.Fields(line)
		switch {
		case len(f) >= 2 && f[0] == "tool":
			pkgs = append(pkgs, f[1])
		case len(f) >= 3 && f[0] == "require":
			required[f[1]] = f[2]
		case len(f) >= 2 && strings.HasPrefix(f[1], "v"):
			required[f[0]] = f[1]
		}
	}
	// A module past v1 ends its path in /vN, which names no program.
	if len(pkgs) != 1 || path.Base(majorSuffix.ReplaceAllString(pkgs[0], "")) != tool {
		return pin{}, fmt.Errorf("tools/%s.mod must hold one tool line, of a package named %s", tool, tool)
	}
	for m := pkgs[0]; m != "."; m = path.Dir(m) {
		if v, ok := required[m]; ok {
			if v != "v"+version {
				return pin{}, fmt.Errorf("tools/%s.mod pins %s %s, and record.json asks %s", tool, m, v, version)
			}
			return pin{Package: pkgs[0]}, nil
		}
	}
	return pin{}, fmt.Errorf("tools/%s.mod requires no module that holds %s", tool, pkgs[0])
}
