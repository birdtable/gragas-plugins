// The second mode: does gragas itself start each plugin's real tool through its manifest? One plugin at a
// time: the rule book at gate/load.sh's book_sha with that plugin alone added and approved, the pinned tool in
// its node_modules, and `gragas prove` of one of the book's own rules over that rule's pair of files. It
// proves with no tool-paths line in the settings first and then with one, and says which form passed.
package main

import (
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
	startVersion = "v0.4.0"
	startCommit  = "dea0150da4cc75d5baeb9eb98094e04eca9df550"
)

// sample is the rule one plugin is proven on: a rule of the book whose pair's finding carries the binding's
// entry as its key.
type sample struct{ rule, entry string }

var samples = map[string]sample{
	"stylelint":     {rule: "web.layout.7", entry: "declaration-property-value-disallowed-list"},
	"html-validate": {rule: "web.tokens.3", entry: "no-inline-style"},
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

// words are what gragas says where a package holds nothing that the manifest points at.
const words = "at its script_at"

// controlRed is nil only where the spoilt run is red for its script_at. gragas's words say so. A tool that is
// not found usually leaves no cell; where one stands, it carries no words, only one of a few reasons, so with
// no tool-paths line a tool that is missing says it too: the same run passed with that one thing as it was.
// With the line the words alone count.
func controlRed(line bool, o outcome, err error) error {
	if err == nil {
		return errors.New("a script_at that names nothing was proven too")
	}
	if strings.Contains(o.said, words) {
		return nil
	}
	missing := func(c cell) bool { return c.Result == "not run" && c.Reason == "tool missing" }
	if !line && len(o.cells) != 0 && !slices.ContainsFunc(o.cells, func(c cell) bool { return !missing(c) }) {
		return nil
	}
	return fmt.Errorf("red for another reason: %w", err)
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

var bookLine = regexp.MustCompile(`(?m)^book_sha=([0-9a-f]{40})$`)

// fetchBook makes dir the rule book at gate/load.sh's book_sha, holding no plugin, with the rule active, so
// that gragas writes its binding into the tool's config.
func fetchBook(root, dir, rule string) error {
	load, err := os.ReadFile(filepath.Join(root, "gate", "load.sh"))
	if err != nil {
		return err
	}
	sha := bookLine.FindSubmatch(load)
	if sha == nil {
		return errors.New("gate/load.sh states no book_sha")
	}
	for _, args := range [][]string{
		{"init", "-q"},
		{"fetch", "-q", "--depth", "1", "https://github.com/birdtable/rulebook", string(sha[1])},
		{"checkout", "-q", "--detach", "FETCH_HEAD"},
	} {
		if _, err := run(dir, nil, "git", args...); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(filepath.Join(dir, "plugins")); err != nil {
		return err
	}
	rules := filepath.Join(dir, "rulebook", "rules.jsonl")
	raw, err := os.ReadFile(rules)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	at := slices.IndexFunc(lines, func(l string) bool { return strings.Contains(l, `"rule_id":"`+rule+`"`) })
	if at < 0 {
		return fmt.Errorf("the book holds no rule %s", rule)
	}
	lines[at] = regexp.MustCompile(`"status":"[a-z]+"`).ReplaceAllLiteralString(lines[at], `"status":"active"`)
	return os.WriteFile(rules, []byte(strings.Join(lines, "\n")), 0o600)
}

// start is one plugin's run, in one form. line, when true, names the tool's script in a tool-paths line.
// spoil, when true, makes the manifest's script_at name nothing: the run must then not be proven.
func start(root, gragas, plugin string, line, spoil bool) (o outcome, _ error) {
	s, ok := samples[plugin]
	if !ok {
		return o, fmt.Errorf("no rule of %s is held here", plugin)
	}
	rel, err := newestBundle(root, plugin)
	if err != nil {
		return o, err
	}
	calls, locked, err := readCalls(root, rel)
	if err != nil {
		return o, err
	}
	p, err := readPin(root, calls.Tool, calls.Version, locked)
	if err != nil {
		return o, err
	}
	if !p.Npm {
		return o, fmt.Errorf("%s is no npm tool, and only those are started here", calls.Tool)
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
	if err := fetchBook(root, book, s.rule); err != nil {
		return o, err
	}
	// The package stands in the book, where script_at is read, and once more outside it: gragas starts no
	// program below the project from a tool-paths line.
	for _, dir := range []string{book, pinned} {
		if err := npmInstall(root, dir, calls.Tool); err != nil {
			return o, err
		}
	}
	// Read only for the line: with none, gragas alone finds the script or misses it.
	var script string
	if line {
		if script, err = scriptOf(pinned, manifest); err != nil {
			return o, err
		}
	}
	if spoil {
		// gragas adds a bundle from a folder <name>/<version>.
		to := filepath.Join(tmp, "spoilt", plugin, filepath.Base(bundle))
		if err := os.CopyFS(to, os.DirFS(bundle)); err != nil {
			return o, err
		}
		programs, _ := manifest["programs"].([]any)
		first, _ := programs[0].(map[string]any)
		at, _ := first["script_at"].(string)
		first["script_at"] = at + ".js"
		if raw, err = json.MarshalIndent(manifest, "", "  "); err != nil {
			return o, err
		}
		if err := os.WriteFile(filepath.Join(to, "manifest.json"), raw, 0o600); err != nil {
			return o, err
		}
		bundle = to
	}
	node, err := ownNode(bin)
	if err != nil {
		return o, err
	}
	if err := keptInPATH(node); err != nil {
		return o, err
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return o, err
	}
	if git, err = filepath.EvalSymlinks(git); err != nil {
		return o, err
	}
	settings := fmt.Sprintf("version: 1\nprograms:\n  git: %q\n", git)
	if line {
		settings += fmt.Sprintf("tool-paths:\n  %q:\n    %q: %q\n", book, calls.Tool+"@"+calls.Version, script)
	}
	config := filepath.Join(tmp, "settings.yaml")
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		return o, err
	}
	env := []string{"XDG_STATE_HOME=" + state, "GRAGAS_CONFIG=" + config, "PATH=" + node + string(os.PathListSeparator) + os.Getenv("PATH")}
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
	// A grid the book may hold already is not this run's.
	grid := filepath.Join(book, "rulebook", "proof", "grid.json")
	if err := os.Remove(grid); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return o, err
	}
	// The exit code is not read: the grid's cells are. run prints the whole report.
	o.said, _ = run(book, env, gragas, "prove", s.rule, "--level", "isolated", "--apply", "--json")
	if spoil {
		listed, _ := run(book, env, gragas, "tools")
		o.said += "\n" + listed
	}
	written, err := os.ReadFile(grid)
	if err != nil {
		err = fmt.Errorf("prove wrote no grid: %w", err)
	} else if o.cells, err = judge(written, calls.Tool, s.rule); err != nil {
		err = fmt.Errorf("prove: %w", err)
	}
	// Why a tool was not found stands in a note that only the plain report has. A dry run has it too.
	if spoil || err != nil {
		plain, _ := run(book, env, gragas, "prove", s.rule, "--level", "isolated")
		o.said += "\n" + plain
	}
	return o, err
}

// starts runs every named plugin in both forms, whatever another's result, and then the other side once, in
// a form that passed. It approves, so it first refuses anywhere but on a GitHub-hosted runner.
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
	var lines []string
	var failed, controlled bool
	for _, plugin := range plugins {
		var passed []bool
		var reds []string
		for _, line := range []bool{false, true} {
			form := "with no tool-paths line"
			if line {
				form = "with a tool-paths line"
			}
			cells, err := start(root, gragas, plugin, line, false)
			if err != nil {
				reds = append(reds, fmt.Sprintf("%s: %v", form, err))
				lines = append(lines, fmt.Sprintf("-- %s %s: red: %v", plugin, form, err))
				continue
			}
			passed = append(passed, line)
			lines = append(lines, fmt.Sprintf("-- %s %s: %s", plugin, form, cells))
		}
		switch {
		case len(passed) == 0:
			failed = true
			lines = append(lines, fmt.Sprintf("RED %s: %s", plugin, strings.Join(reds, " | ")))
			continue
		case passed[0]:
			lines = append(lines, "OK "+plugin+" "+samples[plugin].entry+": started by the settings line; script_at read at approve")
		default:
			lines = append(lines, "OK "+plugin+" "+samples[plugin].entry+": gragas started the tool by its manifest, with no tool-paths line")
		}
		if controlled {
			continue
		}
		controlled = true
		spoilt, err := start(root, gragas, plugin, passed[0], true)
		if bad := controlRed(passed[0], spoilt, err); bad != nil {
			failed = true
			lines = append(lines, fmt.Sprintf("RED control %s: %v", plugin, bad))
		} else {
			lines = append(lines, fmt.Sprintf("OK control %s: a script_at that names nothing is red (%q in gragas's words: %v): %v", plugin, words, strings.Contains(spoilt.said, words), err))
		}
	}
	fmt.Println(strings.Join(lines, "\n"))
	if !controlled {
		return errors.New("no plugin was proven, so the control did not run")
	}
	if failed {
		return errors.New("a plugin is not proven")
	}
	return nil
}
