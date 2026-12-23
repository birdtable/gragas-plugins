// The second mode: does gragas itself start each plugin's real tool through its manifest? For one plugin
// at a time it installs the pinned tool into a made project of one bad and one good file, adds and approves
// the tree's newest bundle, and runs `gragas check`. A node tool is named in no setting, so gragas resolves
// the manifest's program itself. It prints one line a plugin and no document of the project.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// sample is the made project of one plugin: the key its rule binds, the tool's config, and the two files.
type sample struct {
	key       string
	files     map[string]string
	bad, good string
}

var samples = map[string]sample{
	"stylelint": {
		key: "color-no-invalid-hex", bad: "bad.css", good: "good.css",
		files: map[string]string{
			".stylelintrc.json": `{"rules":{"color-no-invalid-hex":true}}` + "\n",
			"bad.css":           "a { color: #ff; }\n",
			"good.css":          "a { color: #fff; }\n",
		},
	},
	"html-validate": {
		key: "no-dup-id", bad: "bad.html", good: "good.html",
		files: map[string]string{
			".htmlvalidate.json": `{"root":true,"rules":{"no-dup-id":"error"}}` + "\n",
			"bad.html":           "<div id=\"one\"></div>\n<div id=\"one\"></div>\n",
			"good.html":          "<div id=\"one\"></div>\n<div id=\"two\"></div>\n",
		},
	},
}

// answerOf is the part of `check --json` that is judged.
type answerOf struct {
	findings   []string
	notChecked map[string]string
}

// proven is nil where gragas started the tool: no not-checked row of the tool, a finding of the rule's key
// in the bad file, and none in the good one.
func proven(tool string, s sample, a answerOf) error {
	if why, ok := a.notChecked[tool]; ok {
		return fmt.Errorf("not checked: %s", why)
	}
	key := "(" + tool + " " + s.key + ")"
	if !slices.ContainsFunc(a.findings, func(f string) bool { return strings.Contains(f, key) && strings.Contains(f, s.bad) }) {
		return fmt.Errorf("no finding of %s in %s, of %d findings", key, s.bad, len(a.findings))
	}
	if slices.ContainsFunc(a.findings, func(f string) bool { return strings.Contains(f, s.good) }) {
		return fmt.Errorf("a finding in %s", s.good)
	}
	return nil
}

// redForScriptAt is nil only where the spoilt run failed with gragas's own words about script_at: a refused add,
// a failed install or a changed document is red too, and proves nothing about the control.
func redForScriptAt(err error) error {
	if err == nil {
		return errors.New("a script_at that names a file was proven too")
	}
	if !strings.Contains(err.Error(), "at its script_at") {
		return fmt.Errorf("red for another reason: %w", err)
	}
	return nil
}

// find is the object below v that holds key.
func find(v any, key string) (map[string]any, bool) {
	switch v := v.(type) {
	case map[string]any:
		if _, ok := v[key]; ok {
			return v, true
		}
		for _, below := range v {
			if m, ok := find(below, key); ok {
				return m, true
			}
		}
	case []any:
		for _, below := range v {
			if m, ok := find(below, key); ok {
				return m, true
			}
		}
	}
	return nil, false
}

func parseCheck(stdout []byte) (answerOf, error) {
	a := answerOf{notChecked: map[string]string{}}
	var doc any
	if err := json.Unmarshal(stdout, &doc); err != nil {
		return a, fmt.Errorf("check gave no JSON document: %w", err)
	}
	held, ok := find(doc, "not_checked")
	if !ok {
		return a, errors.New("check's document holds no not_checked")
	}
	rows, _ := held["not_checked"].([]any)
	for _, row := range rows {
		m, _ := row.(map[string]any)
		tool, _ := m["tool"].(string)
		msg, _ := m["msg"].(string)
		a.notChecked[tool] += msg
	}
	findings, _ := held["findings"].([]any)
	for _, f := range findings {
		b, err := json.Marshal(f)
		if err != nil {
			return a, err
		}
		a.findings = append(a.findings, string(b))
	}
	return a, nil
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

// book is the made project's pin and rule book: one rule that binds the key to the tool.
func book(tool, target, key string) map[string]string {
	rules := "format: 3\npart: go\nconcern: errors\nrules:\n" +
		"  - id: go.errors.1\n    statement: Hold the key.\n    strength: must\n    status: active\n    origin: authored\n    sources:\n      - {ref: effective-go, backs: rule}\n" +
		fmt.Sprintf("    bindings:\n      - {tool: %s, target: %s, key: %s, severity: error, rung: 0, run_point: push}\n", tool, target, key)
	return map[string]string{
		".gragas/pin.json":                   `{"format":1,"rulebook":"example","source":"book","tags":["part:go"]}` + "\n",
		"book/rulebook.yaml":                 "format: 3\nname: example\nversion: 1.0.0\nkind: base\nlicences:\n  rules: CC-BY-4.0\nlanguage: en\nowners: [team-a]\ngovernance:\n  contribution: open\n  decision_required: false\n  trial_releases: 1\n  review_days: 30\n",
		"book/structure.yaml":                "format: 3\nlayers:\n  - slug: language\n    name: Language\n    parts:\n      - slug: go\n        name: Go\n        concerns:\n          - slug: errors\n            name: Errors\nkinds: []\n",
		"book/sources.yaml":                  "format: 3\nsources:\n  - slug: effective-go\n    kind: guide\n    title: Effective Go\n    locator: https://go.dev/doc/effective_go\n    attribution: The Go authors\n    verified: \"2026-11-01\"\n",
		"book/language/go/rules/errors.yaml": rules,
	}
}

// start is one plugin's run. spoil, when true, names a file in the manifest's script_at: the run must then
// not be proven.
func start(root, gragas, plugin string, spoil bool) error {
	s, ok := samples[plugin]
	if !ok {
		return fmt.Errorf("no sample of %s is held here", plugin)
	}
	rel, err := newestBundle(root, plugin)
	if err != nil {
		return err
	}
	calls, locked, err := readCalls(root, rel)
	if err != nil {
		return err
	}
	p := plan{Name: plugin, Calls: calls}
	if p.Pin, err = readPin(root, calls.Tool, calls.Version, locked); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "plugin-start-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if tmp, err = filepath.EvalSymlinks(tmp); err != nil {
		return err
	}
	bin, work, state := filepath.Join(tmp, "bin"), filepath.Join(tmp, "work"), filepath.Join(tmp, "state")
	for _, d := range []string{bin, work, state} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	bundle := filepath.Join(root, filepath.FromSlash(rel))
	manifest := map[string]any{}
	raw, err := os.ReadFile(filepath.Join(bundle, "manifest.json"))
	if err != nil {
		return err
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		return err
	}
	targets, _ := manifest["targets"].([]any)
	if len(targets) == 0 {
		return errors.New("the manifest names no target")
	}
	target, _ := targets[0].(string)
	if spoil {
		// gragas adds a bundle from a folder <name>/<version>.
		to := filepath.Join(tmp, "spoilt", plugin, filepath.Base(bundle))
		if err := os.CopyFS(to, os.DirFS(bundle)); err != nil {
			return err
		}
		programs, _ := manifest["programs"].([]any)
		if len(programs) == 0 {
			return errors.New("the manifest names no program")
		}
		first, _ := programs[0].(map[string]any)
		at, _ := first["script_at"].(string)
		first["script_at"] = at + ".js"
		if raw, err = json.MarshalIndent(manifest, "", "  "); err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(to, "manifest.json"), raw, 0o600); err != nil {
			return err
		}
		bundle = to
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	if git, err = filepath.EvalSymlinks(git); err != nil {
		return err
	}
	settings := fmt.Sprintf("version: 1\nprograms:\n  git: %q\nsandbox: netblock\n", git)
	env := []string{"XDG_STATE_HOME=" + state}
	if p.Pin.Npm {
		if err := npmInstall(root, work, calls.Tool); err != nil {
			return err
		}
		path, err := ownNode(bin)
		if err != nil {
			return err
		}
		env = append(env, "PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
	} else {
		tool, err := install(root, bin, p)
		if err != nil {
			return err
		}
		settings += fmt.Sprintf("tool-paths:\n  %q:\n    %q: %q\n", work, calls.Tool+"@"+calls.Version, tool)
	}
	files := book(calls.Tool, target, s.key)
	for name, text := range s.files {
		files[name] = text
	}
	files[".gitignore"] = "node_modules/\n"
	for name, text := range files {
		to := filepath.Join(work, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(to, []byte(text), 0o600); err != nil {
			return err
		}
	}
	// Beside the project, so no file of it stands in for the settings.
	config := filepath.Join(tmp, "settings.yaml")
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		return err
	}
	env = append(env, "GRAGAS_CONFIG="+config)
	for _, args := range [][]string{{"init", "-q"}, {"add", "-A"}} {
		if _, err := run(work, env, "git", args...); err != nil {
			return err
		}
	}
	if out, err := run(work, env, gragas, "plugin", "add", bundle, "--apply"); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	ref := plugin + "@" + filepath.Base(bundle)
	shown, _ := run(work, env, gragas, "plugin", "approve", ref)
	digest := digestLine.FindStringSubmatch(shown)
	if digest == nil {
		return fmt.Errorf("plugin approve showed no digest to approve: %s", shown)
	}
	if out, err := run(work, env, gragas, "plugin", "approve", ref, "--digest", digest[1], "--apply"); err != nil {
		return fmt.Errorf("%w: %s", err, out)
	}
	// Not through run: the document is judged and not printed. The exit code is the findings' business.
	c := exec.Command(gragas, "check", "--json")
	c.Dir, c.Env = work, append(os.Environ(), env...)
	stdout, err := c.Output()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return err
	}
	a, err := parseCheck(stdout)
	if err != nil {
		return err
	}
	return proven(calls.Tool, s, a)
}

// starts runs every named plugin, whatever another's result, and then the other side once: the first that is
// proven and has a script_at must fail with a file named there. It approves, so it first refuses anywhere but
// on a GitHub-hosted runner.
func starts(dir string, plugins []string) error {
	if err := hosted(); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	bin, err := os.MkdirTemp("", "plugin-start-gragas-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(bin) }()
	gragas, err := buildGragas(root, bin)
	if err != nil {
		return err
	}
	var lines []string
	var failed, controlled bool
	for _, plugin := range plugins {
		if err := start(root, gragas, plugin, false); err != nil {
			failed = true
			lines = append(lines, fmt.Sprintf("RED %s: %v", plugin, err))
			continue
		}
		lines = append(lines, "OK "+plugin+": gragas started the tool")
		if controlled {
			continue
		}
		controlled = true
		err := start(root, gragas, plugin, true)
		if bad := redForScriptAt(err); bad != nil {
			failed = true
			lines = append(lines, fmt.Sprintf("RED control %s: %v", plugin, bad))
		} else {
			lines = append(lines, fmt.Sprintf("OK control %s: a script_at that names a file is red: %v", plugin, err))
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
