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

// startVersion is the release tagged on GRAGAS_PIN's commit, as gate/load.sh states it: the book is read
// with that version.
const startVersion = "v0.3.0"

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
func judge(grid []byte, tool, rule string) (string, error) {
	var doc struct {
		Cells []cell `json:"cells"`
	}
	if err := json.Unmarshal(grid, &doc); err != nil {
		return "", fmt.Errorf("the grid is no JSON document: %w", err)
	}
	var held, red []string
	for _, c := range doc.Cells {
		if c.Tool != tool || !strings.HasPrefix(c.Binding, rule+"#") {
			continue
		}
		reason := c.Reason
		if reason == "" {
			reason = "no reason given"
		}
		line := fmt.Sprintf("%s %s %q (%s)", c.Binding, c.Version, c.Result, reason)
		held = append(held, line)
		if c.Result != "pass" {
			red = append(red, line)
		}
	}
	switch {
	case len(held) == 0:
		return "", fmt.Errorf("the grid holds no cell of %s for %s", tool, rule)
	case len(red) != 0:
		return "", fmt.Errorf("not proven: %s", strings.Join(red, "; "))
	}
	return strings.Join(held, "; "), nil
}

// redForScriptAt is nil only where the spoilt run failed with words about script_at, at whichever step: a
// failed install or a missing document is red too, and proves nothing about the control.
func redForScriptAt(err error) error {
	if err == nil {
		return errors.New("a script_at that names nothing was proven too")
	}
	if !strings.Contains(err.Error(), "script_at") {
		return fmt.Errorf("red for another reason: %w", err)
	}
	return nil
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
		return "", fmt.Errorf("%s holds nothing at its script_at %s", from, at)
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
// spoil, when true, makes the manifest's script_at name nothing: the run must then not be proven. It returns
// the rule's cells.
func start(root, gragas, plugin string, line, spoil bool) (string, error) {
	s, ok := samples[plugin]
	if !ok {
		return "", fmt.Errorf("no rule of %s is held here", plugin)
	}
	rel, err := newestBundle(root, plugin)
	if err != nil {
		return "", err
	}
	calls, locked, err := readCalls(root, rel)
	if err != nil {
		return "", err
	}
	p, err := readPin(root, calls.Tool, calls.Version, locked)
	if err != nil {
		return "", err
	}
	if !p.Npm {
		return "", fmt.Errorf("%s is no npm tool, and only those are started here", calls.Tool)
	}
	// The job's own temporary folder: no other account writes above it, as one does above /tmp.
	tmp, err := os.MkdirTemp(os.Getenv("RUNNER_TEMP"), "plugin-start-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return "", err
	}
	bin, book, pinned, state := filepath.Join(tmp, "bin"), filepath.Join(tmp, "book"), filepath.Join(tmp, "pinned"), filepath.Join(tmp, "state")
	for _, d := range []string{bin, book, pinned, state} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return "", err
		}
	}
	bundle := filepath.Join(root, filepath.FromSlash(rel))
	manifest := map[string]any{}
	raw, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		return "", err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return "", err
	}
	if err := fetchBook(root, book, s.rule); err != nil {
		return "", err
	}
	// The package stands in the book, where script_at is read, and once more outside it: gragas starts no
	// program below the project from a tool-paths line.
	for _, dir := range []string{book, pinned} {
		if err := npmInstall(root, dir, calls.Tool); err != nil {
			return "", err
		}
	}
	script, err := scriptOf(pinned, manifest)
	if err != nil {
		return "", err
	}
	if spoil {
		// gragas adds a bundle from a folder <name>/<version>.
		to := filepath.Join(tmp, "spoilt", plugin, filepath.Base(bundle))
		if err := os.CopyFS(to, os.DirFS(bundle)); err != nil {
			return "", err
		}
		programs, _ := manifest["programs"].([]any)
		first, _ := programs[0].(map[string]any)
		at, _ := first["script_at"].(string)
		first["script_at"] = at + ".js"
		if raw, err = json.MarshalIndent(manifest, "", "  "); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(to, "manifest.json"), raw, 0o600); err != nil {
			return "", err
		}
		bundle = to
	}
	node, err := ownNode(bin)
	if err != nil {
		return "", err
	}
	if err := keptInPATH(node); err != nil {
		return "", err
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	if git, err = filepath.EvalSymlinks(git); err != nil {
		return "", err
	}
	settings := fmt.Sprintf("version: 1\nprograms:\n  git: %q\n", git)
	if line {
		settings += fmt.Sprintf("tool-paths:\n  %q:\n    %q: %q\n", book, calls.Tool+"@"+calls.Version, script)
	}
	config := filepath.Join(tmp, "settings.yaml")
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		return "", err
	}
	env := []string{"XDG_STATE_HOME=" + state, "GRAGAS_CONFIG=" + config, "PATH=" + node + string(os.PathListSeparator) + os.Getenv("PATH")}
	if out, err := run(book, env, gragas, "plugin", "add", bundle, "--apply"); err != nil {
		return "", fmt.Errorf("plugin add refused: %w: %s", err, out)
	}
	ref := plugin + "@" + filepath.Base(bundle)
	shown, _ := run(book, env, gragas, "plugin", "approve", ref)
	digest := digestLine.FindStringSubmatch(shown)
	if digest == nil {
		return "", fmt.Errorf("plugin approve showed no digest to approve: %s", shown)
	}
	if out, err := run(book, env, gragas, "plugin", "approve", ref, "--digest", digest[1], "--apply"); err != nil {
		return "", fmt.Errorf("plugin approve refused: %w: %s", err, out)
	}
	// A grid the book may hold already is not this run's.
	grid := filepath.Join(book, "rulebook", "proof", "grid.json")
	if err := os.Remove(grid); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	// The exit code is not read: the grid's cells are. run prints the whole report.
	report, _ := run(book, env, gragas, "prove", s.rule, "--level", "isolated", "--apply", "--json")
	written, err := os.ReadFile(grid)
	if err != nil {
		return "", fmt.Errorf("prove wrote no grid: %w: %s", err, firstScriptAt(report))
	}
	cells, err := judge(written, calls.Tool, s.rule)
	if err != nil {
		return "", fmt.Errorf("prove: %w", err)
	}
	return cells, nil
}

// firstScriptAt is the first line of out that names script_at, or nothing: a refusal's reason may stand in
// what a step printed and not in its error.
func firstScriptAt(out string) string {
	for _, l := range strings.Split(out, "\n") {
		if strings.Contains(l, "script_at") {
			return l
		}
	}
	return ""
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
	commit, err := pinOf(root, "GRAGAS_PIN")
	if err != nil {
		return err
	}
	if _, err := run(root, []string{"GOWORK=off", "GOFLAGS=-mod=mod", "GOPRIVATE=github.com/birdtable", "GOBIN=" + bin},
		"go", "install", "-ldflags", "-X main.version="+startVersion+" -X main.commit="+commit,
		"github.com/birdtable/gragas/cmd/gragas@"+commit); err != nil {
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
			lines = append(lines, "OK "+plugin+": started by the settings line; script_at read at approve")
		default:
			lines = append(lines, "OK "+plugin+": gragas started the tool by its manifest, with no tool-paths line")
		}
		if controlled {
			continue
		}
		controlled = true
		_, err := start(root, gragas, plugin, passed[0], true)
		if bad := redForScriptAt(err); bad != nil {
			failed = true
			lines = append(lines, fmt.Sprintf("RED control %s: %v", plugin, bad))
		} else {
			lines = append(lines, fmt.Sprintf("OK control %s: a script_at that names nothing is red: %v", plugin, err))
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
