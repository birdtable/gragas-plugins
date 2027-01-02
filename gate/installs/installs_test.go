package installs

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Masterminds/semver/v3"
	"go.yaml.in/yaml/v3"
)

// root is the repository's top, from this module's folder.
var root = filepath.Join("..", "..")

// window is the release-age window of supply.age.1: a row's clear date is its released date and this much.
const window = 7 * 24 * time.Hour

// floating are the released bundles whose install names a package at no exact release. They stay as released, since
// a released bundle never changes, and the next version of each pins. The list only shrinks: a bundle is never added.
var floating = []string{}

// peerWaived are the manifests whose npm install carries --legacy-peer-deps, each with its reason. The flag waives npm's
// peer check for the whole install, so it is held to this list and refused anywhere else: a released bundle stays on it,
// and a new entry is a change to this gate file, which gate review reads.
var peerWaived = map[string]string{
	// The eslint entries end when eslint-plugin-react's peer range admits the eslint we install: the live job's
	// TestTheEslintPeerWaiverHasNotEnded (peerwaiver_live_test.go, build tag live) reads the registry and is red from that release on.
	"plugins/eslint/5.2.2/plugin.json": "eslint-plugin-react 7.37.5 does not admit the eslint we install (its peer range stops at ^9.7) and has no later release; ends when one's range admits it",
	"plugins/eslint/adapter.yaml":      "the adapter embedded in eslint 5.2.2, which installs what that bundle installs; ends with the manifest's",
}

var (
	npmPackage = regexp.MustCompile(`^((?:@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*)@((?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*))$`)
	goModule   = regexp.MustCompile(`^[a-z0-9][a-z0-9.\-_~/]*@v(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)\.(?:0|[1-9][0-9]*)$`)
	bundleDir  = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)
	day        = "2006-01-02"
)

// row is one package of plugins/installs.yaml, at the one release the bundles of its plugin install.
type row struct {
	Plugin   string `yaml:"plugin"`
	Package  string `yaml:"package"`
	Version  string `yaml:"version"`
	Released string `yaml:"released"`
	Clear    string `yaml:"clear"`
	Licence  string `yaml:"licence"`
	Source   string `yaml:"source"`
}

// manifestWiring is where a manifest keeps its install words (plugin.json, contract 3).
type manifestWiring struct {
	Wiring *struct {
		Install []string `json:"install"`
	} `json:"wiring"`
}

// wiring is where an adapter (under preset) keeps its install words (adapter.yaml stays YAML).
type wiring struct {
	Preset *struct {
		Wiring *struct {
			Install []string `yaml:"install"`
		} `yaml:"wiring"`
	} `yaml:"preset"`
}

func manifestInstallOf(b []byte) ([]string, error) {
	var w manifestWiring
	if err := json.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.Wiring != nil {
		return w.Wiring.Install, nil
	}
	return nil, nil
}

func adapterInstallOf(b []byte) ([]string, error) {
	var w wiring
	if err := yaml.Unmarshal(b, &w); err != nil {
		return nil, err
	}
	if w.Preset != nil && w.Preset.Wiring != nil {
		return w.Preset.Wiring.Install, nil
	}
	return nil, nil
}

// analyzers is the one package `go get -tool` may name: the command of the rulebook's own analyzers, at the release the
// project pins.
const analyzers = "github.com/birdtable/rulebook/checkers/go-analyzers/v3/cmd/go-analyzers@v{version}"

// released reads RELEASES: the first field of each line that is not a comment or a blank, <name>/v<version>.
func released(fsys fs.FS) (map[string]bool, error) {
	b, err := fs.ReadFile(fsys, "RELEASES")
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out[strings.Fields(line)[0]] = true
	}
	return out, sc.Err()
}

// rows reads plugins/installs.yaml, and says what is wrong with each row on its own, a clear date after today
// among it: a release inside the window has no row yet.
func rows(fsys fs.FS, today time.Time) ([]row, []string) {
	b, err := fs.ReadFile(fsys, "plugins/installs.yaml")
	if err != nil {
		return nil, []string{fmt.Sprintf("plugins/installs.yaml: %v", err)}
	}
	var doc struct {
		Packages []row `yaml:"packages"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(b))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return nil, []string{fmt.Sprintf("plugins/installs.yaml: %v", err)}
	}
	var bad []string
	seen := map[string]bool{}
	for i, r := range doc.Packages {
		at := fmt.Sprintf("plugins/installs.yaml: row %d (%s %s)", i+1, r.Plugin, r.Package)
		if r.Plugin == "" || r.Package == "" || r.Licence == "" {
			bad = append(bad, at+": plugin, package and licence are each required")
		}
		if m := npmPackage.FindStringSubmatch(r.Package + "@" + r.Version); m == nil || m[1] != r.Package {
			bad = append(bad, fmt.Sprintf("%s: %q is not one exact release of a package", at, r.Package+"@"+r.Version))
		}
		if !strings.HasPrefix(r.Source, "https://") {
			bad = append(bad, fmt.Sprintf("%s: the source %q is not an https url", at, r.Source))
		}
		on, err1 := time.Parse(day, r.Released)
		clearOn, err2 := time.Parse(day, r.Clear)
		switch {
		case err1 != nil || err2 != nil:
			bad = append(bad, fmt.Sprintf("%s: released %q and clear %q are each a date, %s", at, r.Released, r.Clear, day))
		case clearOn.Sub(on) != window:
			bad = append(bad, fmt.Sprintf("%s: clear is %s, and released %s and the 7-day window make %s", at, r.Clear, r.Released, on.Add(window).Format(day)))
		case clearOn.After(today):
			bad = append(bad, fmt.Sprintf("%s: clear is %s, after today %s: the release is inside the window", at, r.Clear, today.Format(day)))
		}
		key := r.Plugin + " " + r.Package
		if seen[key] {
			bad = append(bad, at+": the plugin names this package in another row: one release a package a plugin")
		}
		seen[key] = true
	}
	return doc.Packages, bad
}

// words says what is wrong with one install, at where, for the plugin name: an npm install names each package at the
// release its row holds, with --save-exact unless it installs globally, and a go install names each module at an
// exact tag. used gets each row the install names.
func words(where, name string, install []string, table []row, used map[int]bool, peerWaived map[string]string) []string {
	if len(install) < 3 {
		return []string{fmt.Sprintf("%s: the install %q names no package", where, install)}
	}
	var bad []string
	switch {
	case install[0] == "npm" && (install[1] == "install" || install[1] == "i"):
		global, exact, packages := false, false, 0
		for _, w := range install[2:] {
			switch {
			case w == "-g" || w == "--global":
				global = true
			case w == "--save-exact" || w == "-E":
				exact = true
			case w == "--save-dev" || w == "-D":
			case w == "--legacy-peer-deps":
				// Waives npm's peer check for the whole install, so only a manifest on peerWaived carries it.
				if _, ok := peerWaived[where]; !ok {
					bad = append(bad, fmt.Sprintf("%s: the install passes --legacy-peer-deps, which waives npm's peer check for the whole install and is held to the named manifests of peerWaived", where))
				}
			case strings.HasPrefix(w, "-"):
				bad = append(bad, fmt.Sprintf("%s: the install passes %q, a flag this check does not allow (only -g, --save-dev, --save-exact and --legacy-peer-deps)", where, w))
			default:
				packages++
				m := npmPackage.FindStringSubmatch(w)
				if m == nil {
					bad = append(bad, fmt.Sprintf("%s: the install names %q, which is not one exact release", where, w))
					continue
				}
				i := slices.IndexFunc(table, func(r row) bool { return r.Plugin == name && r.Package == m[1] })
				switch {
				case i < 0:
					bad = append(bad, fmt.Sprintf("%s: %s has no row of plugin %s in plugins/installs.yaml", where, m[1], name))
				case table[i].Version != m[2]:
					bad = append(bad, fmt.Sprintf("%s: the install names %s, and its row holds %s", where, w, table[i].Version))
				default:
					used[i] = true
				}
			}
		}
		if packages == 0 {
			bad = append(bad, fmt.Sprintf("%s: the install %q names no package", where, install))
		}
		if !global && !exact {
			bad = append(bad, where+": the install has no --save-exact, so the package.json it writes holds a range")
		}
	case install[0] == "go" && install[1] == "install":
		modules := 0
		for _, w := range install[2:] {
			if strings.HasPrefix(w, "-") {
				if !strings.HasPrefix(w, "-ldflags=") && !strings.HasPrefix(w, "-tags=") {
					bad = append(bad, fmt.Sprintf("%s: the install passes %q, a flag this check does not allow (only -ldflags= and -tags=)", where, w))
				}
				continue
			}
			modules++
			if !goModule.MatchString(w) {
				bad = append(bad, fmt.Sprintf("%s: the install names %q, which is not a module at an exact tag", where, w))
			}
		}
		if modules == 0 {
			bad = append(bad, fmt.Sprintf("%s: the install %q names no module", where, install))
		}
	case install[0] == "go" && install[1] == "get":
		// The one `go get -tool` read is the go plugin's analyzers, into tools/go.mod: exactly these five words. The module is
		// written out and the version is the placeholder gragas fills from the rulebook's pin (an exact semver tag), so it
		// needs no row. Another module, a dist-tag or branch in the version, and any other word are refused.
		if !slices.Equal(install, []string{"go", "get", "-modfile=tools/go.mod", "-tool", analyzers}) || name != "go" {
			bad = append(bad, fmt.Sprintf("%s: the install %q is not the go plugin's go get -modfile=tools/go.mod -tool %s, the only go get this check reads", where, install, analyzers))
		}
	default:
		bad = append(bad, fmt.Sprintf("%s: the install %q is not an npm install or a go install, which is all this check reads", where, install))
	}
	return bad
}

// requiredPinned says what is wrong with the packages a bundle's build requires: the built file imports each, and a
// project is asked to install it, so one at an exact release is held to a row as an install's word is. used gets
// each such row. A range names no one release and is not read.
func requiredPinned(where, name string, manifest []byte, table []row, used map[int]bool) []string {
	var m struct {
		Build struct {
			Requires []struct{ Name, Versions string }
		}
	}
	if err := json.Unmarshal(manifest, &m); err != nil {
		return []string{fmt.Sprintf("%s: %v", where, err)}
	}
	var bad []string
	for _, r := range m.Build.Requires {
		version, exact := strings.CutPrefix(r.Versions, "=")
		if !exact {
			continue
		}
		i := slices.IndexFunc(table, func(t row) bool { return t.Plugin == name && t.Package == r.Name })
		switch {
		case i < 0:
			bad = append(bad, fmt.Sprintf("%s: the build requires %s, which has no row of plugin %s in plugins/installs.yaml", where, r.Name, name))
		case table[i].Version != version:
			bad = append(bad, fmt.Sprintf("%s: the build requires %s at %s, and its row holds %s", where, r.Name, version, table[i].Version))
		default:
			used[i] = true
		}
	}
	return bad
}

// newer says whether bundle folder a is a later version than b, each three numbers.
func newer(a, b string) bool {
	return semver.MustParse(a).GreaterThan(semver.MustParse(b))
}

// check says what is wrong with the install words of the tree fsys: each bundle's, each adapter's, and the rows and
// the floating list they are held to. Nothing is wrong when it says nothing.
func check(fsys fs.FS, floating []string, peerWaived map[string]string, today time.Time) []string {
	rel, err := released(fsys)
	if err != nil {
		return []string{fmt.Sprintf("RELEASES: %v", err)}
	}
	table, bad := rows(fsys, today)
	used := map[int]bool{}
	manifests, err := fs.Glob(fsys, "plugins/*/*/plugin.json")
	if err != nil {
		return append(bad, fmt.Sprintf("plugins/*/*/plugin.json: %v", err))
	}
	newest := map[string]string{}
	installs := map[string][]string{}
	for _, m := range manifests {
		bundle := path.Dir(m)
		name, version := path.Base(path.Dir(bundle)), path.Base(bundle)
		if !bundleDir.MatchString(version) {
			bad = append(bad, fmt.Sprintf("%s: the bundle's folder is not a version of three numbers", bundle))
			continue
		}
		if v, ok := newest[name]; !ok || newer(version, v) {
			newest[name] = version
		}
		b, err := fs.ReadFile(fsys, m)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", m, err))
			continue
		}
		install, err := manifestInstallOf(b)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", m, err))
			continue
		}
		key := name + "/" + version
		installs[key] = install
		if slices.Contains(floating, key) {
			continue
		}
		bad = append(bad, requiredPinned(m, name, b, table, used)...)
		if len(install) == 0 {
			continue
		}
		bad = append(bad, words(m, name, install, table, used, peerWaived)...)
	}
	for _, key := range slices.Sorted(maps.Keys(peerWaived)) {
		if _, err := fs.Stat(fsys, key); err != nil {
			bad = append(bad, fmt.Sprintf("peerWaived names %s, which is not in the tree: drop it from the list", key))
		}
	}
	for _, key := range floating {
		name, version, _ := strings.Cut(key, "/")
		if _, ok := installs[key]; !ok {
			bad = append(bad, fmt.Sprintf("floating names %s, which has no plugin.json: drop it from the list", key))
		}
		if !rel[name+"/v"+version] {
			bad = append(bad, fmt.Sprintf("floating names %s, which RELEASES does not: only a released bundle stays as released", key))
		}
	}
	adapters, err := fs.Glob(fsys, "plugins/*/adapter.yaml")
	if err != nil {
		return append(bad, fmt.Sprintf("plugins/*/adapter.yaml: %v", err))
	}
	for _, a := range adapters {
		name := path.Base(path.Dir(a))
		b, err := fs.ReadFile(fsys, a)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", a, err))
			continue
		}
		install, err := adapterInstallOf(b)
		if err != nil {
			bad = append(bad, fmt.Sprintf("%s: %v", a, err))
			continue
		}
		if version, ok := newest[name]; ok && !reflect.DeepEqual(install, installs[name+"/"+version]) {
			bad = append(bad, fmt.Sprintf("%s: the embedded adapter installs %q, and its newest bundle, %s, %q", a, install, version, installs[name+"/"+version]))
			continue
		}
		if len(install) > 0 {
			bad = append(bad, words(a, name, install, table, used, peerWaived)...)
		}
	}
	for i, r := range table {
		if !used[i] {
			bad = append(bad, fmt.Sprintf("plugins/installs.yaml: row %d (%s %s@%s) is installed by no bundle and no adapter: drop it", i+1, r.Plugin, r.Package, r.Version))
		}
	}
	slices.Sort(bad)
	return bad
}

// TestInstallsArePinned: every bundle that is not a released floating one, and every plugin's embedded adapter,
// installs each package at one exact release, as plugins/installs.yaml holds it, past the release-age window.
func TestInstallsArePinned(t *testing.T) {
	if bad := check(os.DirFS(root), floating, peerWaived, time.Now().UTC()); len(bad) > 0 {
		t.Fatalf("the install words are not pinned:\n%s", strings.Join(bad, "\n"))
	}
}

// cleanFloating is the floating list of the clean tree.
var cleanFloating = []string{"eslint/1.0.2"}

// cleanToday is the day the clean tree is checked on: each of its rows is clear by then.
var cleanToday = time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)

// clean is a tree that check passes: a released floating bundle, a pinned npm bundle with its adapter, and a go one.
func clean() fstest.MapFS {
	return fstest.MapFS{
		"RELEASES": {Data: []byte("# name/vversion object commit digest\neslint/v1.0.2 a b c\n")},
		"plugins/installs.yaml": {Data: []byte(`packages:
  - {plugin: eslint, package: eslint, version: 10.16.0, released: "2026-11-27", clear: "2026-12-04", licence: MIT, source: "https://www.npmjs.com/package/eslint/v/10.16.0"}
  - {plugin: eslint, package: "@eslint/js", version: 10.0.1, released: "2026-02-06", clear: "2026-02-13", licence: MIT, source: "https://www.npmjs.com/package/@eslint/js/v/10.0.1"}
`)},
		"plugins/eslint/1.0.2/plugin.json":        {Data: []byte("{\"wiring\": {\"install\": [\"npm\", \"install\", \"--save-dev\", \"eslint@latest\", \"@eslint/js@latest\"]}}\n")},
		"plugins/eslint/1.0.3/plugin.json":        {Data: []byte("{\"wiring\": {\"install\": [\"npm\", \"install\", \"--save-dev\", \"--save-exact\", \"eslint@10.16.0\", \"@eslint/js@10.0.1\"]}}\n")},
		"plugins/eslint/adapter.yaml":             {Data: []byte("preset:\n  wiring:\n    install:\n      - npm\n      - install\n      - --save-dev\n      - --save-exact\n      - eslint@10.16.0\n      - \"@eslint/js@10.0.1\"\n")},
		"plugins/golangci-lint/1.0.3/plugin.json": {Data: []byte("{\"wiring\": {\"install\": [\"go\", \"install\", \"github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0\"]}}\n")},
		"plugins/go/3.0.1/plugin.json":            {Data: []byte("{\"wiring\": {\"install\": [\"go\", \"get\", \"-modfile=tools/go.mod\", \"-tool\", \"" + analyzers + "\"]}}\n")},
		"plugins/golangci-lint/adapter.yaml":      {Data: []byte("preset:\n  wiring:\n    install: [go, install, github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0]\n")},
	}
}

// edit is the clean tree with the one text from replaced by to in file f; the plant fails at its edit if from is not
// there once.
func edit(t *testing.T, f, from, to string) fstest.MapFS {
	t.Helper()
	tree := clean()
	s := string(tree[f].Data)
	if strings.Count(s, from) != 1 {
		t.Fatalf("plant: %s holds %q %d times", f, from, strings.Count(s, from))
	}
	tree[f] = &fstest.MapFile{Data: []byte(strings.Replace(s, from, to, 1))}
	return tree
}

func TestTheCleanTreePasses(t *testing.T) {
	if bad := check(clean(), cleanFloating, nil, cleanToday); len(bad) > 0 {
		t.Fatalf("the clean tree is refused:\n%s", strings.Join(bad, "\n"))
	}
}

// TestATreeWithNoBundleHoldsItsAdaptersAndRows: with no bundle in the tree each adapter's install is still held to
// its rows, and a row nothing names is refused, so main's rows hold in a tree that has no bundle yet.
func TestATreeWithNoBundleHoldsItsAdaptersAndRows(t *testing.T) {
	tree := clean()
	for k := range tree {
		if strings.HasSuffix(k, "/plugin.json") {
			delete(tree, k)
		}
	}
	if bad := check(tree, nil, nil, cleanToday); len(bad) > 0 {
		t.Fatalf("a tree with no bundle, its adapters and their rows is refused:\n%s", strings.Join(bad, "\n"))
	}
	missing := clean()
	for k := range missing {
		if strings.HasSuffix(k, "/plugin.json") {
			delete(missing, k)
		}
	}
	missing["plugins/installs.yaml"] = &fstest.MapFile{Data: []byte("packages:\n  - {plugin: eslint, package: eslint, version: 10.16.0, released: \"2026-11-27\", clear: \"2026-12-04\", licence: MIT, source: \"https://www.npmjs.com/package/eslint/v/10.16.0\"}\n")}
	if bad := check(missing, nil, nil, cleanToday); !strings.Contains(strings.Join(bad, "\n"), "has no row of plugin eslint") {
		t.Fatalf("an adapter package with no row, with no bundle, is not refused: %v", bad)
	}
	extra := clean()
	for k := range extra {
		if strings.HasSuffix(k, "/plugin.json") {
			delete(extra, k)
		}
	}
	delete(extra, "plugins/eslint/adapter.yaml")
	if bad := check(extra, nil, nil, cleanToday); !strings.Contains(strings.Join(bad, "\n"), "is installed by no bundle and no adapter") {
		t.Fatalf("a row no adapter and no bundle names is not refused: %v", bad)
	}
}

// TestOneBundleBesideABundleLessAdapterIsGreen: a tree with one plugin's bundle and another plugin's adapter, with no
// bundle, keeps that adapter's rows and is green, so a bundle branch never drops the rows of the plugins beside it.
func TestOneBundleBesideABundleLessAdapterIsGreen(t *testing.T) {
	tree := clean()
	for k := range tree {
		if strings.HasSuffix(k, "/plugin.json") && !strings.HasPrefix(k, "plugins/golangci-lint/") {
			delete(tree, k)
		}
	}
	if bad := check(tree, nil, nil, cleanToday); len(bad) > 0 {
		t.Fatalf("one bundle beside a bundle-less adapter and its rows is refused:\n%s", strings.Join(bad, "\n"))
	}
	delete(tree, "plugins/eslint/adapter.yaml")
	if bad := check(tree, nil, nil, cleanToday); !strings.Contains(strings.Join(bad, "\n"), "is installed by no bundle and no adapter") {
		t.Fatalf("the rows of the adapter taken away are not refused: %v", bad)
	}
}

// TestEachPlantIsRefused: each plant breaks one thing the check holds, and the check names it.
func TestEachPlantIsRefused(t *testing.T) {
	bundle, adapter, table := "plugins/eslint/1.0.3/plugin.json", "plugins/eslint/adapter.yaml", "plugins/installs.yaml"
	golang := "plugins/golangci-lint/1.0.3/plugin.json"
	goVet := "plugins/go/3.0.1/plugin.json"
	plants := []struct {
		name string
		tree func(t *testing.T) fstest.MapFS
		want string
	}{
		{"a dist-tag", func(t *testing.T) fstest.MapFS { return edit(t, bundle, "eslint@10.16.0", "eslint@latest") }, `"eslint@latest", which is not one exact release`},
		{"a required package with no row", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, `{"wiring"`, `{"build": {"requires": [{"name": "globals", "versions": "=17.0.0"}]}, "wiring"`)
		}, "the build requires globals, which has no row"},
		{"a required package at another release than its row", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, `{"wiring"`, `{"build": {"requires": [{"name": "eslint", "versions": "=10.15.0"}]}, "wiring"`)
		}, "the build requires eslint at 10.15.0, and its row holds 10.16.0"},
		{"a range", func(t *testing.T) fstest.MapFS { return edit(t, bundle, `"@eslint/js@10.0.1"`, `"@eslint/js@^10.0.1"`) }, `"@eslint/js@^10.0.1", which is not one exact release`},
		{"a bare name", func(t *testing.T) fstest.MapFS { return edit(t, bundle, "eslint@10.16.0", "eslint") }, `"eslint", which is not one exact release`},
		{"a prerelease", func(t *testing.T) fstest.MapFS { return edit(t, bundle, "eslint@10.16.0", "eslint@10.17.0-rc.0") }, `"eslint@10.17.0-rc.0", which is not one exact release`},
		{"no --save-exact", func(t *testing.T) fstest.MapFS { return edit(t, bundle, "\"--save-exact\", ", "") }, "no --save-exact"},
		{"another release than the row", func(t *testing.T) fstest.MapFS { return edit(t, bundle, "eslint@10.16.0", "eslint@10.15.0") }, "the install names eslint@10.15.0, and its row holds 10.16.0"},
		{"a package with no row", func(t *testing.T) fstest.MapFS { return edit(t, bundle, `"@eslint/js@10.0.1"`, `"globals@17.0.0"`) }, "globals has no row of plugin eslint"},
		{"the adapter apart from its bundle", func(t *testing.T) fstest.MapFS { return edit(t, adapter, "eslint@10.16.0", "eslint@latest") }, "the embedded adapter installs"},
		{"a go install at latest", func(t *testing.T) fstest.MapFS {
			return edit(t, "plugins/golangci-lint/1.0.3/plugin.json", "@v2.15.0", "@latest")
		}, "which is not a module at an exact tag"},
		{"an installer the check does not read", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, "[\"npm\", \"install\",", "[\"pnpm\", \"add\",")
		}, "is not an npm install or a go install"},
		{"a clear date inside the window", func(t *testing.T) fstest.MapFS { return edit(t, table, `clear: "2026-12-04"`, `clear: "2026-12-01"`) }, "clear is 2026-12-01, and released 2026-11-27 and the 7-day window make 2026-12-04"},
		{"a release still inside the window", func(t *testing.T) fstest.MapFS {
			return edit(t, table, `released: "2026-11-27", clear: "2026-12-04"`, `released: "2026-12-08", clear: "2026-12-15"`)
		}, "clear is 2026-12-15, after today 2026-12-09: the release is inside the window"},
		{"a row no install names", func(t *testing.T) fstest.MapFS {
			return edit(t, table, "packages:\n", "packages:\n  - {plugin: eslint, package: globals, version: 17.0.0, released: \"2026-01-01\", clear: \"2026-01-08\", licence: MIT, source: \"https://www.npmjs.com/package/globals\"}\n")
		}, "is installed by no bundle and no adapter"},
		{"a row with a range", func(t *testing.T) fstest.MapFS { return edit(t, table, "version: 10.16.0", "version: ^10.16.0") }, `"eslint@^10.16.0" is not one exact release of a package`},
		{"an npm flag that can move the registry", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, "\"--save-dev\", ", "\"--save-dev\", \"--registry=https://registry.example\", ")
		}, `passes "--registry=https://registry.example", a flag this check does not allow`},
		{"go get -tool at latest", func(t *testing.T) fstest.MapFS {
			return edit(t, goVet, "@v{version}", "@latest")
		}, "is not the go plugin's go get -modfile=tools/go.mod -tool " + analyzers},
		{"go get -tool at a branch", func(t *testing.T) fstest.MapFS {
			return edit(t, goVet, "@v{version}", "@{branch}")
		}, "is not the go plugin's go get -modfile=tools/go.mod -tool " + analyzers},
		{"go get -tool of a literal module with no row", func(t *testing.T) fstest.MapFS {
			return edit(t, goVet, analyzers, "example.test/analyzers/cmd/vetlint@v1.0.0")
		}, "is not the go plugin's go get -modfile=tools/go.mod -tool " + analyzers},
		{"go get -tool with an extra argument", func(t *testing.T) fstest.MapFS {
			return edit(t, goVet, "@v{version}\"", "@v{version}\", \"-u\"")
		}, "is not the go plugin's go get -modfile=tools/go.mod -tool " + analyzers},
		{"go get -tool into the project's own go.mod", func(t *testing.T) fstest.MapFS {
			return edit(t, goVet, "\"-modfile=tools/go.mod\", ", "")
		}, "is not the go plugin's go get -modfile=tools/go.mod -tool " + analyzers},
		{"a go flag beyond -ldflags and -tags", func(t *testing.T) fstest.MapFS {
			return edit(t, golang, "[\"go\", \"install\", ", "[\"go\", \"install\", \"-modfile=other.mod\", ")
		}, `passes "-modfile=other.mod", a flag this check does not allow`},
		{"--legacy-peer-deps on a manifest peerWaived does not name", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, "\"--save-dev\", ", "\"--save-dev\", \"--legacy-peer-deps\", ")
		}, "plugins/eslint/1.0.3/plugin.json: the install passes --legacy-peer-deps, which waives npm's peer check for the whole install and is held to the named manifests of peerWaived"},
		{"an npm install of no package", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, `, "eslint@10.16.0", "@eslint/js@10.0.1"]`, "]")
		}, "names no package"},
		{"a go install of no module", func(t *testing.T) fstest.MapFS {
			return edit(t, golang, ", \"github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.15.0\"]", ", \"-tags=netgo\"]")
		}, "names no module"},
		{"a bundle folder that is not a version", func(t *testing.T) fstest.MapFS {
			tree := clean()
			tree["plugins/eslint/latest/plugin.json"] = &fstest.MapFile{Data: tree[bundle].Data}
			return tree
		}, "plugins/eslint/latest: the bundle's folder is not a version of three numbers"},
		{"a manifest that does not parse", func(t *testing.T) fstest.MapFS { return edit(t, bundle, `{"wiring"`, `{"wiring" [`) }, "plugins/eslint/1.0.3/plugin.json: invalid character"},
		{"an adapter that does not parse", func(t *testing.T) fstest.MapFS { return edit(t, adapter, "preset:\n", "preset: [\n") }, "plugins/eslint/adapter.yaml: yaml:"},
		{"no RELEASES", func(t *testing.T) fstest.MapFS {
			tree := clean()
			delete(tree, "RELEASES")
			return tree
		}, "RELEASES: open RELEASES"},
		{"no register", func(t *testing.T) fstest.MapFS {
			tree := clean()
			delete(tree, table)
			return tree
		}, "plugins/installs.yaml: open plugins/installs.yaml"},
		{"a register field the check does not know", func(t *testing.T) fstest.MapFS {
			return edit(t, table, "version: 10.16.0,", "version: 10.16.0, tag: latest,")
		}, "field tag not found"},
		{"a row without its licence", func(t *testing.T) fstest.MapFS {
			return edit(t, table, `licence: MIT, source: "https://www.npmjs.com/package/eslint/v/10.16.0"`, `source: "https://www.npmjs.com/package/eslint/v/10.16.0"`)
		}, "plugin, package and licence are each required"},
		{"a source not over https", func(t *testing.T) fstest.MapFS {
			return edit(t, table, `"https://www.npmjs.com/package/eslint/v/10.16.0"`, `"http://www.npmjs.com/package/eslint/v/10.16.0"`)
		}, `the source "http://www.npmjs.com/package/eslint/v/10.16.0" is not an https url`},
		{"a date that is not a day", func(t *testing.T) fstest.MapFS {
			return edit(t, table, `released: "2026-11-27"`, `released: "27 Nov 2026"`)
		}, "are each a date"},
		{"a package in two rows", func(t *testing.T) fstest.MapFS {
			return edit(t, table, "packages:\n", "packages:\n  - {plugin: eslint, package: eslint, version: 10.15.0, released: \"2026-11-13\", clear: \"2026-11-20\", licence: MIT, source: \"https://www.npmjs.com/package/eslint/v/10.15.0\"}\n")
		}, "names this package in another row"},
		{"an install of one word", func(t *testing.T) fstest.MapFS {
			return edit(t, bundle, `["npm", "install", "--save-dev", "--save-exact", "eslint@10.16.0", "@eslint/js@10.0.1"]`, `["npm"]`)
		}, `the install ["npm"] names no package`},
		{"a floating bundle RELEASES does not name", func(t *testing.T) fstest.MapFS { return edit(t, "RELEASES", "eslint/v1.0.2 a b c\n", "") }, "floating names eslint/1.0.2, which RELEASES does not"},
	}
	for _, p := range plants {
		t.Run(p.name, func(t *testing.T) {
			bad := check(p.tree(t), cleanFloating, nil, cleanToday)
			if !slices.ContainsFunc(bad, func(s string) bool { return strings.Contains(s, p.want) }) {
				t.Fatalf("want a refusal holding %q, got:\n%s", p.want, strings.Join(bad, "\n"))
			}
		})
	}
}

// TestARowTheBuildAloneRequiresIsUsed: a package no install names, which the bundle's build requires for some
// entries alone, keeps its row.
func TestARowTheBuildAloneRequiresIsUsed(t *testing.T) {
	const bundle = "plugins/eslint/1.0.3/plugin.json"
	tree := edit(t, bundle, `{"wiring"`, `{"build": {"requires": [{"name": "globals", "versions": "=17.0.0"}]}, "wiring"`)
	const table = "plugins/installs.yaml"
	row := "  - {plugin: eslint, package: globals, version: 17.0.0, released: \"2026-11-01\", clear: \"2026-11-08\", licence: MIT, source: \"https://www.npmjs.com/package/globals/v/17.0.0\"}\n"
	tree[table] = &fstest.MapFile{Data: append(append([]byte{}, tree[table].Data...), row...)}
	if bad := check(tree, cleanFloating, nil, cleanToday); len(bad) > 0 {
		t.Fatalf("a row the build requires is refused:\n%s", strings.Join(bad, "\n"))
	}
}

// TestPeerWaiverHoldsOnItsListedManifests: the flag passes on the manifests peerWaived names, the bundle and its adapter,
// and is refused on the same bundle once the list does not name it.
func TestPeerWaiverHoldsOnItsListedManifests(t *testing.T) {
	tree := edit(t, "plugins/eslint/1.0.3/plugin.json", "\"--save-dev\", ", "\"--save-dev\", \"--legacy-peer-deps\", ")
	adapter := string(tree["plugins/eslint/adapter.yaml"].Data)
	tree["plugins/eslint/adapter.yaml"] = &fstest.MapFile{Data: []byte(strings.Replace(adapter, "      - --save-dev\n", "      - --save-dev\n      - --legacy-peer-deps\n", 1))}
	listed := map[string]string{"plugins/eslint/1.0.3/plugin.json": "test", "plugins/eslint/adapter.yaml": "test"}
	if bad := check(tree, cleanFloating, listed, cleanToday); len(bad) > 0 {
		t.Fatalf("the listed manifests are refused:\n%s", strings.Join(bad, "\n"))
	}
	if bad := check(tree, cleanFloating, nil, cleanToday); len(bad) != 2 {
		t.Fatalf("want the bundle and the adapter each refused with the list empty, got:\n%s", strings.Join(bad, "\n"))
	}
}

// TestANewFloatingBundleIsRefused: a new bundle that floats is refused, since the floating list names it not.
func TestAFloatingEntryWithNoBundleIsRefused(t *testing.T) {
	bad := check(clean(), append([]string{"eslint/0.9.9"}, cleanFloating...), nil, cleanToday)
	if !slices.Contains(bad, "floating names eslint/0.9.9, which has no plugin.json: drop it from the list") {
		t.Fatalf("a floating entry with no bundle passes:\n%s", strings.Join(bad, "\n"))
	}
}

func TestANewFloatingBundleIsRefused(t *testing.T) {
	tree := clean()
	tree["plugins/eslint/1.0.4/plugin.json"] = &fstest.MapFile{Data: []byte("{\"wiring\": {\"install\": [\"npm\", \"install\", \"--save-dev\", \"eslint@latest\"]}}\n")}
	bad := check(tree, cleanFloating, nil, cleanToday)
	if !slices.ContainsFunc(bad, func(s string) bool {
		return strings.HasPrefix(s, "plugins/eslint/1.0.4/plugin.json: ") && strings.Contains(s, `"eslint@latest"`)
	}) {
		t.Fatalf("a new floating bundle passes:\n%s", strings.Join(bad, "\n"))
	}
}

// TestAPeerWaiverWithNoManifestIsRefused: a name on peerWaived whose folder is gone is red, as one on floating is.
func TestAPeerWaiverWithNoManifestIsRefused(t *testing.T) {
	bad := check(clean(), cleanFloating, map[string]string{"plugins/eslint/0.9.9/plugin.json": "a reason"}, cleanToday)
	if !slices.Contains(bad, "peerWaived names plugins/eslint/0.9.9/plugin.json, which is not in the tree: drop it from the list") {
		t.Fatalf("a peer waiver with no manifest passes:\n%s", strings.Join(bad, "\n"))
	}
}
