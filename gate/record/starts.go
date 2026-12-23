// The second mode: does gragas itself start each plugin's real tool through its manifest? One plugin at a
// time: the rule book at startBook with that plugin alone added and approved, the pinned tool in a folder
// outside the book named by a tool-paths line, `gragas validate`, and `gragas prove` of one of the book's own
// rules over that rule's pair of files. The control is the same call without the line. script_at is read for no
// start by this gragas, so nothing here holds it.
package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The gragas that is asked, a release and the commit it is tagged on, moved together. It is not GRAGAS_PIN:
// under 0.3.0 cells of the rule book failed with no reason.
const (
	startVersion = "v0.5.0"
	startCommit  = "3c9a1fa43e4023389f3d4521dff12ff25bdc41a9"
	// startBook is the rule book's commit, this check's own: gate/load.sh's is older.
	startBook = "63cf2713214d7684fcfdd92de9598fd4c0608c88"
)

// sample is the rule one plugin is proven on: a rule of the book whose pair's finding carries the binding's
// entry as its key.
type sample struct {
	rule, entry string
	target      string // of the binding, "source" where empty
	level       string // the run level prove is asked for, "isolated" where empty
	// pair is for a rule the book holds no pair for: the check's own, a bad and a good file of pairPath,
	// planted in this run's copy of the book.
	pair     map[string]string
	pairPath string
	// tool and version stand in for testdata/record.json where the newest bundle holds none. The version is
	// still held to the lock's.
	tool, version string
	// needsGo puts a copy of the job's Go toolchain on the run's PATH.
	needsGo bool
}

var samples = map[string]sample{
	// code.size.4 is bound to revive's argument-limit, the setting golangci-lint refused under 4.1.0.
	"golangci-lint": {rule: "code.size.4", entry: "revive", needsGo: true},
	"dependency-cruiser": {rule: "arch.layers.4", entry: "no-circular", pairPath: "src/index.js", pair: map[string]string{
		"bad.js":  "import \"./index.js\";\n\nexport const one = 1;\n",
		"good.js": "export const one = 1;\n",
	}},
	"spectral":      {rule: "service.contract.3", entry: "operation-operationId", target: "api-spec", level: "sandboxed"},
	"stylelint":     {rule: "web.layout.7", entry: "declaration-property-value-disallowed-list"},
	"html-validate": {rule: "web.tokens.3", entry: "no-inline-style"},
	"gitleaks":      {rule: "web.delivery.9", entry: "aws-access-token"},
	"knip":          {rule: "code.duplication.4", entry: "duplicates"},
	"actionlint":    {rule: "supply.workflows.2", entry: "syntax-check"},
	"eslint":        {rule: "code.size.1", entry: "max-lines"},
	"markdownlint":  {rule: "docs.markdown.1", entry: "MD001", tool: "markdownlint-cli2", version: "0.24.0"},
	"squawk":        {rule: "postgres.migrations.6", entry: "require-concurrent-index-creation", target: "migration"},
	"syncpack":      {rule: "supply.install.9", entry: "DiffersToHighestOrLowestSemver"},
	"zizmor":        {rule: "supply.workflows.3", entry: "excessive-permissions"},
}

type cell struct {
	Tool    string `json:"tool"`
	Binding string `json:"binding"`
	Version string `json:"tool_version"`
	Result  string `json:"result"`
	Reason  string `json:"reason"`
}

// judge reads the grid prove wrote. It returns the rule's cells of the tool, and an error unless there is at
// least one and every one passed: a cell that did not run is red.
func judge(grid []byte, tool, rule string) ([]cell, error) {
	var doc struct {
		Cells []cell `json:"cells"`
	}
	if err := json.Unmarshal(grid, &doc); err != nil {
		return nil, fmt.Errorf("the grid is no JSON document: %w", err)
	}
	var held []cell
	var red []string
	for _, c := range doc.Cells {
		if c.Tool != tool || !strings.HasPrefix(c.Binding, rule+"#") {
			continue
		}
		held = append(held, c)
		if c.Result != "pass" {
			red = append(red, c.String())
		}
	}
	// A level the runner cannot give says nothing of the plugin, and is not to be read as a tool not found.
	if slices.ContainsFunc(held, func(c cell) bool { return c.Reason == "sandbox missing" }) {
		return held, errors.New("gragas could not set its network block on this runner, so this job did not ask whether it starts the tool")
	}
	switch {
	case len(held) == 0:
		return nil, fmt.Errorf("the grid holds no cell of %s for %s", tool, rule)
	case len(red) != 0:
		return held, fmt.Errorf("not proven: %s", strings.Join(red, "; "))
	}
	return held, nil
}

func (c cell) String() string {
	reason := c.Reason
	if reason == "" {
		reason = "no reason given"
	}
	return fmt.Sprintf("%s %s %q (%s)", c.Binding, c.Version, c.Result, reason)
}

// outcome is what one run showed: the rule's cells, and what gragas said of a refusal or of the proof.
type outcome struct {
	cells []cell
	said  string
}

func (o outcome) String() string {
	lines := make([]string, len(o.cells))
	for i, c := range o.cells {
		lines[i] = c.String()
	}
	return strings.Join(lines, "; ")
}

// words are what gragas says of a program below the project, where no line names one outside it.
const words = "a pinned find takes no program below the project"

// controlRed is nil only where the run without the line is red for that: gragas's words say so, and no cell
// of the rule shows anything but a tool that is missing.
func controlRed(o outcome, err error) error {
	if err == nil {
		return errors.New("the tool was proven with no tool-paths line too")
	}
	if !strings.Contains(o.said, words) {
		return fmt.Errorf("red for another reason: %w", err)
	}
	for _, c := range o.cells {
		if c.Result != "not run" || c.Reason != "tool missing" {
			return fmt.Errorf("red for another reason beside it: %s", c)
		}
	}
	return nil
}

// reported is nil when the JSON report in said holds a passed cell of the rule under the entry: the bad file
// of the rule's pair was found under that key, and the good one was clean.
func reported(said, tool string, s sample) error {
	want := tool + " " + cmp.Or(s.target, "source") + ": " + s.entry
	var found func(v any) bool
	found = func(v any) bool {
		switch v := v.(type) {
		case map[string]any:
			if v["rule"] == s.rule && v["entry"] == want && v["result"] == "pass" {
				return true
			}
			for _, x := range v {
				if found(x) {
					return true
				}
			}
		case []any:
			return slices.ContainsFunc(v, found)
		}
		return false
	}
	at := strings.Index(said, "{\n")
	var doc any
	if at < 0 || json.NewDecoder(strings.NewReader(said[at:])).Decode(&doc) != nil {
		return errors.New("prove printed no JSON report")
	}
	if !found(doc) {
		return fmt.Errorf("the report holds no passed cell of %s under %q", s.rule, want)
	}
	return nil
}

// toolOf is the tool's id in the book, which is the plugin's name for most.
func (s sample) toolOf(plugin string) string { return cmp.Or(s.tool, plugin) }

// callsOf is readCalls, or for a sample that names its tool and version, those two and the npm package of the
// tool's name.
func callsOf(root, bundle string, s sample) (calls, string, error) {
	if s.tool == "" {
		return readCalls(root, bundle)
	}
	return calls{Tool: s.tool, Version: s.version}, "node_modules/" + s.tool, nil
}

// newestBundle is plugins/<plugin>/<the highest version>.
func newestBundle(root, plugin string) (string, error) {
	entries, err := os.ReadDir(filepath.Join(root, "plugins", plugin))
	if err != nil {
		return "", err
	}
	version := func(name string) (parts []int) {
		for _, s := range strings.Split(name, ".") {
			n, _ := strconv.Atoi(s)
			parts = append(parts, n)
		}
		return parts
	}
	var held []string
	for _, e := range entries {
		if e.IsDir() && toolVersion.MatchString(e.Name()) {
			held = append(held, e.Name())
		}
	}
	if len(held) == 0 {
		return "", fmt.Errorf("plugins/%s: %w", plugin, fs.ErrNotExist)
	}
	return "plugins/" + plugin + "/" + slices.MaxFunc(held, func(a, b string) int { return slices.Compare(version(a), version(b)) }), nil
}

// scriptOf is the file the manifest's first program names below the project: script_at is a pointer into
// the package's own manifest.
func scriptOf(project string, manifest map[string]any) (string, error) {
	programs, _ := manifest["programs"].([]any)
	if len(programs) == 0 {
		return "", errors.New("the manifest names no program")
	}
	first, _ := programs[0].(map[string]any)
	from, _ := first["manifest"].(string)
	at, _ := first["script_at"].(string)
	file := filepath.Join(project, filepath.FromSlash(from))
	raw, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	for _, step := range strings.Split(strings.TrimPrefix(at, "/"), "/") {
		m, _ := v.(map[string]any)
		v = m[step]
	}
	script, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("no file name is read from %s under %s", from, at)
	}
	return filepath.Join(filepath.Dir(file), filepath.FromSlash(script)), nil
}

// ownGo copies the job's Go toolchain below tmp and returns its bin folder, for the reason ownNode copies node.
func ownGo(root, tmp string) (string, error) {
	c := exec.Command("go", "env", "GOROOT")
	c.Dir = root
	out, err := c.Output()
	if err != nil {
		return "", fmt.Errorf("go env GOROOT: %w", err)
	}
	from, err := filepath.EvalSymlinks(strings.TrimSpace(string(out)))
	if err != nil {
		return "", err
	}
	to := filepath.Join(tmp, "go")
	if _, err := run(root, nil, "cp", "-R", from, to); err != nil {
		return "", err
	}
	bin := filepath.Join(to, "bin")
	return bin, keptInPATH(bin)
}

// plantPair writes the check's own pair of s.rule into the book at dir and names it in tool's binding. It
// refuses where the binding has one already.
func plantPair(dir, tool string, s sample) error {
	book := filepath.Join(dir, "rulebook")
	folder := filepath.Join(book, "pairs", s.rule, "1")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return err
	}
	for name, text := range s.pair {
		if err := os.WriteFile(filepath.Join(folder, name), []byte(text), 0o600); err != nil {
			return err
		}
	}
	bindings := filepath.Join(book, "bindings.jsonl")
	raw, err := os.ReadFile(bindings)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	key := `"rule_id":"` + s.rule + `"`
	at := slices.IndexFunc(lines, func(l string) bool {
		return strings.Contains(l, key) && strings.Contains(l, `"tool_id":"`+tool+`"`)
	})
	if at < 0 || strings.Contains(lines[at], `"pair":`) {
		return fmt.Errorf("bindings.jsonl holds no row of %s for %s without a pair", tool, s.rule)
	}
	lines[at] = strings.Replace(lines[at], key, `"pair":1,"pair_path":"`+s.pairPath+`",`+key, 1)
	if err := os.WriteFile(bindings, []byte(strings.Join(lines, "\n")), 0o600); err != nil {
		return err
	}
	pairs := filepath.Join(book, "example_pairs.jsonl")
	if raw, err = os.ReadFile(pairs); err != nil {
		return err
	}
	raw = append(raw, `{"number":1,`+key+`,"target":"source"}`+"\n"...)
	return os.WriteFile(pairs, raw, 0o600)
}

// placeInBook copies the built program to the path below the project that the manifest's first program names.
func placeInBook(book, built string, manifest map[string]any) error {
	programs, _ := manifest["programs"].([]any)
	if len(programs) == 0 {
		return errors.New("the manifest names no program")
	}
	first, _ := programs[0].(map[string]any)
	at, _ := first["path"].(string)
	if !filepath.IsLocal(filepath.FromSlash(at)) {
		return fmt.Errorf("the manifest's program has no path below the project: %q", at)
	}
	to := filepath.Join(book, filepath.FromSlash(at))
	if _, err := copyFile(built, to); err != nil {
		return err
	}
	return os.Chmod(to, 0o700)
}

// keptInPATH refuses a folder that gragas would leave out of a run's PATH: one that it, or a folder above it,
// lets another account write to.
func keptInPATH(dir string) error {
	for d := dir; ; d = filepath.Dir(d) {
		info, err := os.Stat(d)
		if err != nil {
			return err
		}
		if info.Mode().Perm()&0o022 != 0 {
			return fmt.Errorf("node's copy stands below %s, mode %o, which another account can write to: prove would leave it out of PATH", d, info.Mode().Perm())
		}
		if filepath.Dir(d) == d {
			return nil
		}
	}
}

// fetchBook makes dir the rule book at startBook, holding no plugin, with the rule active, so
// that gragas writes its binding into the tool's config.
func fetchBook(dir, rule, tool string) error {
	for _, args := range [][]string{
		{"init", "-q"},
		{"fetch", "-q", "--depth", "1", "https://github.com/birdtable/rulebook", startBook},
		{"checkout", "-q", "--detach", "FETCH_HEAD"},
	} {
		if _, err := run(dir, nil, "git", args...); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(dir, "plugins")); err != nil {
		return err
	}
	return holdBook(dir, rule, tool)
}

// holdBook sets the rule active in the book at dir, and takes tool off the presets written by hand:
// gragas refuses a book that holds one by hand which an installed plugin serves.
func holdBook(dir, rule, tool string) error {
	// set writes to in place of was, in the one row of file that holds key.
	set := func(file, key string, was *regexp.Regexp, to string) error {
		path := filepath.Join(dir, "rulebook", file)
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		lines := strings.Split(string(raw), "\n")
		at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, key) })
		if at < 0 {
			return fmt.Errorf("%s holds no row with %s", file, key)
		}
		lines[at] = was.ReplaceAllLiteralString(lines[at], to)
		return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
	}
	if err := set("rules.jsonl", `"rule_id":"`+rule+`"`, regexp.MustCompile(`"status":"[a-z]+"`), `"status":"active"`); err != nil {
		return err
	}
	return set("tools.jsonl", `"tool_id":"`+tool+`"`, regexp.MustCompile(`"hand_written_presets":true`), `"hand_written_presets":false`)
}

// pairRef is a binding's pair, and its path where it has one.
var pairRef = regexp.MustCompile(`"pair":\d+,("pair_path":"(?:[^"\\]|\\.)*",)?`)

// narrow takes the pair off every binding of tool in the book at dir but rule's. prove widens a named rule with a placed
// case to every placed case of its tool; a binding with no pair places nothing and stays in the preset, so the tool
// still loads every setting. Run it after validate, which holds an active rule to its pair.
func narrow(dir, tool, rule string) error {
	path := filepath.Join(dir, "rulebook", "bindings.jsonl")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	for i, l := range lines {
		if strings.Contains(l, `"tool_id":"`+tool+`"`) && !strings.Contains(l, `"rule_id":"`+rule+`"`) {
			lines[i] = pairRef.ReplaceAllLiteralString(l, "")
		}
	}
	return os.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o600)
}

// ownInstall is npm's arguments for the manifest's own install command, which names every package the plugin pins,
// or nil where the manifest installs some other way. The repository's lock may hold fewer of them.
func ownInstall(manifest map[string]any) []string {
	wiring, _ := manifest["wiring"].(map[string]any)
	words, _ := wiring["install"].([]any)
	var args []string
	for _, w := range words {
		if word, ok := w.(string); ok {
			args = append(args, word)
		}
	}
	if len(args) < 3 || args[0] != "npm" || args[1] != "install" {
		return nil
	}
	return append(args[1:], "--ignore-scripts", "--no-audit", "--no-fund", "--registry="+registry)
}

// settingsText is the run's settings before its tool-paths line. gragas's sandboxed level has an adapter only under
// sandbox: netblock, and its default is none.
func settingsText(s sample, git string) string {
	text := fmt.Sprintf("version: 1\nprograms:\n  git: %q\n", git)
	if s.level == "sandboxed" {
		text += "sandbox: netblock\n"
	}
	return text
}

// start is one plugin's run. line, when true, names the tool's script outside the book in a tool-paths line.
func start(root, gragas, plugin string, line bool) (o outcome, _ error) {
	s, ok := samples[plugin]
	if !ok {
		return o, fmt.Errorf("no rule of %s is held here", plugin)
	}
	rel, err := newestBundle(root, plugin)
	if err != nil {
		return o, err
	}
	calls, locked, err := callsOf(root, rel, s)
	if err != nil {
		return o, err
	}
	p, err := readPin(root, calls.Tool, calls.Version, locked)
	if err != nil {
		return o, err
	}
	// The job's own temporary folder: no other account writes above it, as one does above /tmp.
	tmp, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "plugin-start-")
	if err != nil {
		return o, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return o, err
	}
	bin, book, pinned, state := filepath.Join(tmp, "bin"), filepath.Join(tmp, "book"), filepath.Join(tmp, "pinned"), filepath.Join(tmp, "state")
	for _, d := range []string{bin, book, pinned, state} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return o, err
		}
	}
	bundle := filepath.Join(root, filepath.FromSlash(rel))
	manifest := map[string]any{}
	raw, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		return o, err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return o, err
	}
	if err := fetchBook(book, s.rule, calls.Tool); err != nil {
		return o, err
	}
	if s.pair != nil {
		if err := plantPair(book, calls.Tool, s); err != nil {
			return o, err
		}
	}
	// The tool stands in the book, as a project holds it, and once more outside it: gragas starts no program
	// below the project, so only that one can be named.
	var script string
	if p.Npm {
		for _, dir := range []string{book, pinned} {
			if err := npmInstall(root, dir, calls.Tool); err != nil {
				return o, err
			}
			if args := ownInstall(manifest); args != nil {
				if _, err := run(dir, nil, "npm", args...); err != nil {
					return o, err
				}
			}
		}
		if line {
			if script, err = scriptOf(pinned, manifest); err != nil {
				return o, err
			}
		}
	} else {
		// A row of tools.yaml is fetched, not built.
		var flags []string
		if !p.Row {
			if flags, err = buildFlags(raw, p.Package, calls.Version); err != nil {
				return o, err
			}
		}
		out := filepath.Join(pinned, "bin")
		if err := os.Mkdir(out, 0o700); err != nil {
			return o, err
		}
		built, err := install(root, out, plan{Calls: calls, Pin: p, Flags: flags})
		if err != nil {
			return o, err
		}
		if err := placeInBook(book, built, manifest); err != nil {
			return o, err
		}
		if line {
			script = built
		}
	}
	node, err := ownNode(bin)
	if err != nil {
		return o, err
	}
	if err := keptInPATH(node); err != nil {
		return o, err
	}
	path := node
	if s.needsGo {
		goBin, err := ownGo(root, tmp)
		if err != nil {
			return o, err
		}
		path += string(os.PathListSeparator) + goBin
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return o, err
	}
	if git, err = filepath.EvalSymlinks(git); err != nil {
		return o, err
	}
	settings := settingsText(s, git)
	if line {
		settings += fmt.Sprintf("tool-paths:\n  %q:\n    %q: %q\n", book, calls.Tool+"@"+calls.Version, script)
	}
	config := filepath.Join(tmp, "settings.yaml")
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		return o, err
	}
	env := []string{"XDG_STATE_HOME=" + state, "GRAGAS_CONFIG=" + config, "PATH=" + path + string(os.PathListSeparator) + os.Getenv("PATH")}
	if out, err := run(book, env, gragas, "plugin", "add", bundle, "--apply"); err != nil {
		o.said = out
		return o, fmt.Errorf("plugin add refused: %w: %s", err, out)
	}
	ref := plugin + "@" + filepath.Base(bundle)
	shown, _ := run(book, env, gragas, "plugin", "approve", ref)
	digest := digestLine.FindStringSubmatch(shown)
	if digest == nil {
		o.said = shown
		return o, fmt.Errorf("plugin approve showed no digest to approve: %s", shown)
	}
	if out, err := run(book, env, gragas, "plugin", "approve", ref, "--digest", digest[1], "--apply"); err != nil {
		o.said = out
		return o, fmt.Errorf("plugin approve refused: %w: %s", err, out)
	}
	// A fault of the book is red by its own words; run prints them whole.
	if out, err := run(book, env, gragas, "validate"); err != nil {
		o.said = out
		return o, fmt.Errorf("gragas validate: %w", err)
	}
	if err := narrow(book, calls.Tool, s.rule); err != nil {
		return o, err
	}
	// A grid the book may hold already is not this run's.
	grid := filepath.Join(book, "rulebook", "proof", "grid.json")
	if err := os.Remove(grid); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return o, err
	}
	// The exit code is not read: the grid's cells are. run prints the whole report.
	o.said, _ = run(book, env, gragas, "prove", s.rule, "--level", cmp.Or(s.level, "isolated"), "--apply", "--json")
	written, err := os.ReadFile(grid)
	if err != nil {
		err = fmt.Errorf("prove wrote no grid: %w", err)
	} else if o.cells, err = judge(written, calls.Tool, s.rule); err != nil {
		err = fmt.Errorf("prove: %w", err)
	}
	// Why a tool was not found stands in a note that only the plain report has. A dry run has it too.
	if err != nil {
		plain, _ := run(book, env, gragas, "prove", s.rule, "--level", cmp.Or(s.level, "isolated"))
		o.said += "\n" + plain
	}
	return o, err
}

// starts runs every named plugin with the line and then without it, whatever another's result. It approves, so it first refuses anywhere but on a GitHub-hosted runner.
func starts(dir string, plugins []string) error {
	if err := hosted(); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	bin, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "plugin-start-gragas-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(bin) }()
	if _, err := run(root, []string{"GOWORK=off", "GOFLAGS=-mod=mod", "GOPRIVATE=github.com/birdtable", "GOBIN=" + bin},
		"go", "install", "-ldflags", "-X main.version="+startVersion+" -X main.commit="+startCommit,
		"github.com/birdtable/gragas/cmd/gragas@"+startCommit); err != nil {
		return err
	}
	gragas := filepath.Join(bin, "gragas")
	if _, err := run(root, nil, gragas, "version"); err != nil {
		return err
	}
	// Each line is printed once it is known, so a run cancelled at its time limit keeps what it proved.
	var failed bool
	for _, plugin := range plugins {
		s := samples[plugin]
		o, err := start(root, gragas, plugin, true)
		if err == nil {
			err = reported(o.said, s.toolOf(plugin), s)
		}
		if err != nil {
			failed = true
			fmt.Printf("RED %s: %v\n", plugin, err)
		} else {
			fmt.Printf("-- %s: %s\nOK %s %s: started by a tool-paths line\n", plugin, o, plugin, s.entry)
		}
		o, err = start(root, gragas, plugin, false)
		if bad := controlRed(o, err); bad != nil {
			failed = true
			fmt.Printf("RED control %s: %v\n", plugin, bad)
		} else {
			fmt.Printf("OK control %s: without the line, %q\n", plugin, words)
		}
	}
	if failed {
		return errors.New("a plugin is not proven")
	}
	return nil
}
