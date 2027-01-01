// A trial, never merged: it runs the tree's own bundles with gragas at the pin
// of gate/pins.conf, in made-up projects and a made-up rulebook.
package configs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// trialEnv is a new home with git's made-up person.
func trialEnv(t *testing.T) []string {
	t.Helper()
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	return append(freshHome(owned(t)), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
}

// trialScopedRelease is releaseBook over a book whose rule has a path scope: a
// release hands a plugin the paths of a rule's scope, and the small book's
// rules name files alone.
func trialScopedRelease(t *testing.T, p project, tool, target, bundle, id string, manifest map[string]any) release {
	t.Helper()
	files := tables(p, tool, target)
	const rules = "rulebook/lang/go/rules/errors.jsonl"
	if !strings.Contains(files[rules], `"tags":[`) {
		t.Fatalf("the small book's rules are not in the form this reads: %s", files[rules])
	}
	files[rules] = strings.ReplaceAll(files[rules], `"tags":[`, `"scopes":["yaml-files"],"tags":[`)
	files["rulebook/dimensions.jsonl"] += `{"description":"Path","dimension_id":"path","when_missing":"nothing"}` + "\n"
	files["rulebook/tags.jsonl"] += `{"description":"YAML files","dimension_id":"path","position":1,"tag_id":"yaml-files"}` + "\n"
	files["rulebook/scopes.jsonl"] = `{"description":"YAML files","scope_id":"yaml-files"}` + "\n"
	files["rulebook/scope_tags.jsonl"] = `{"is_excluded":false,"scope_id":"yaml-files","tag_id":"yaml-files"}` + "\n"
	files["rulebook/tag_matchers.jsonl"] = `{"matcher_kind":"path","name":null,"pattern":"**/*.yaml","tag_id":"yaml-files"}` + "\n"
	build, ok := manifest["build"].(map[string]any)
	if !ok {
		t.Fatalf("the manifest of %s holds no build object", p.plugin)
	}
	inputs, ok := build["inputs"].([]any)
	if !ok {
		t.Fatalf("the manifest of %s holds no build.inputs list", p.plugin)
	}
	for _, input := range inputs {
		name, _ := input.(string)
		files["presets/"+tool+"/"+name] = "{}\n"
	}
	top := owned(t)
	book, out := filepath.Join(top, "book"), filepath.Join(top, "releases")
	for name, text := range files {
		write(t, filepath.Join(book, filepath.FromSlash(name)), text)
	}
	checkers := filepath.Join(top, "checkers")
	for _, dir := range []string{out, checkers} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bin := gragas(t)
	env := trialEnv(t)
	run(t, book, env, "git", "init", "--quiet")
	run(t, book, env, "git", "config", "user.name", "Example Person")
	run(t, book, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(book, book, env, bin, bundle, id); err != nil {
		t.Fatal(err)
	}
	run(t, book, env, bin, "preset", "--apply")
	run(t, book, env, "git", "add", "-A")
	run(t, book, env, "git", "commit", "--quiet", "-m", "the small book")
	run(t, book, env, bin, "release", "--releases", out, "--checkers", checkers, "--apply")
	made, err := os.ReadDir(out)
	if err != nil || len(made) != 1 {
		t.Fatalf("%s holds %d releases, want one: %v", out, len(made), err)
	}
	bare := filepath.ToSlash(filepath.Join(top, "book.git"))
	run(t, book, env, bin, "release", "tag", filepath.Join(out, made[0].Name()), "--apply")
	run(t, book, env, "git", "clone", "--quiet", "--bare", book, bare)
	return release{from: bare, version: made[0].Name()}
}

// TestTrialInstalledRunScript: the run script a release placed is held by
// check: as placed, edited, put back and removed.
func TestTrialInstalledRunScript(t *testing.T) {
	onHostedRunner(t)
	const rego = "package gragas.pinned\n\ndeny contains msg if {\n\tinput.image == \"latest\"\n\tmsg := \"the image is latest\"\n}\n"
	options, err := json.Marshal(map[string]string{"rego": rego})
	if err != nil {
		t.Fatal(err)
	}
	p := project{name: "conftest", plugin: "conftest", want: read, glob: "**/*.yaml", ownLines: true,
		bound: []binding{{key: "pinned", options: string(options)}}}
	from, err := filepath.Abs(bundle(t, p.plugin))
	if err != nil {
		t.Fatal(err)
	}
	manifest := readManifest(t, from)
	tool, _ := manifest["tool"].(string)
	version, _ := manifest["version"].(string)
	targets, _ := manifest["targets"].([]any)
	if tool == "" || version == "" || len(targets) == 0 {
		t.Fatalf("the manifest names tool %q, version %q and targets %v", tool, version, targets)
	}
	target, _ := targets[0].(string)
	dir := owned(t)
	write(t, filepath.Join(dir, "go.mod"), "module example.invalid/project\n\ngo 1.25\n")
	write(t, filepath.Join(dir, "main.go"), "package main\n\nfunc main() {}\n")
	write(t, filepath.Join(dir, "deploy.yaml"), "image: v1\n")
	run(t, dir, nil, "git", "init", "--quiet")
	bin := gragas(t)
	program, err := installed("conftest")()
	if err != nil {
		t.Fatal(err)
	}
	env := append(trialEnv(t), "GRAGAS_CONFIG="+settingsFile(t, from, program, sandboxOf(read)))
	made := trialScopedRelease(t, p, tool, target, from, p.plugin+"@"+version, manifest)
	env = append(env, "GRAGAS_BASE_REF=base", "COLUMNS=10000")
	pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)

	const name = ".gragas/presets/conftest/run.sh"
	file := filepath.Join(dir, filepath.FromSlash(name))
	placed, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("init placed no %s: %v", name, err)
	}
	check := func(step string) (string, int) {
		out, code := try(dir, env, bin, "check")
		t.Logf("TRIAL %s: check ended %d\n%s", step, code, out)
		return out, code
	}
	silent := func(step string) {
		if out, _ := check(step); strings.Contains(out, "run.sh") {
			t.Errorf("%s: check speaks of run.sh", step)
		}
	}
	named := func(step, how string) {
		out, code := check(step)
		if code != 1 {
			t.Errorf("%s: check ended %d, want 1", step, code)
		}
		for _, want := range []string{name, "installed-file-differs", how} {
			if !strings.Contains(out, want) {
				t.Errorf("%s: check does not say %q", step, want)
			}
		}
	}
	silent("1 as built")
	write(t, file, string(placed)+"# edited\n")
	named("2 edited", "has the digest")
	write(t, file, string(placed))
	silent("3 put back")
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	named("4 removed", "is gone")
}

// TestTrialProveShellCheck: a good and a bad example of two rules run through
// `gragas prove`, one pair of a script with an ending and one pair of a script
// without.
func TestTrialProveShellCheck(t *testing.T) {
	onHostedRunner(t)
	shellcheck, err := exec.LookPath("shellcheck")
	if err != nil {
		t.Fatal(err)
	}
	env := trialEnv(t)
	dir := owned(t)
	said, _, code := output(t, dir, env, shellcheck, "--version")
	if code != 0 || !strings.Contains(string(said), "version: 0.12.0") {
		t.Fatalf("%s is not ShellCheck 0.12.0: %d\n%s", shellcheck, code, said)
	}
	from, err := filepath.Abs(bundle(t, "shellcheck"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)

	rule := func(id, key, value, path string) string {
		return `{"id":"` + id + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"pairs":[{"number":1,"target":"source"}],"bindings":[{"tool":"shellcheck","target":"source","entry":"` + key + `",` +
			value + `"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"` + path + `"}]}` + "\n"
	}
	files := tables(project{bound: []binding{}}, "shellcheck", "source")
	files["rulebook/lang/go/rules/errors.jsonl"] = rule("go.errors.1", "severity", `"value":"warning",`, "scripts/enter.sh") +
		rule("go.errors.2", "SC2086", "", "bin/deploy")
	files["rulebook/pairs/go.errors.1/1/good.sh"] = "#!/bin/sh\ncd /tmp || exit 1\n"
	files["rulebook/pairs/go.errors.1/1/bad.sh"] = "#!/bin/sh\ncd /tmp\n"
	files["rulebook/pairs/go.errors.2/1/good.sh"] = "#!/bin/sh\necho \"$1\"\n"
	files["rulebook/pairs/go.errors.2/1/bad.sh"] = "#!/bin/sh\necho $1\n"
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}

	bin := gragas(t)
	env = append(env, "GRAGAS_CONFIG="+toolSettings(t, "shellcheck@0.12.0", shellcheck, sandboxOf(read)), "COLUMNS=10000")
	run(t, dir, env, "git", "init", "--quiet")
	run(t, dir, env, "git", "config", "user.name", "Example Person")
	run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(dir, dir, env, bin, from, "shellcheck@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the small book")

	out, code := try(dir, env, bin, "prove", "--apply", "--level", "isolated", "--json")
	// The exit code speaks for every binding: the grid's cells are what is judged.
	t.Logf("TRIAL prove ended %d\n%s", code, out)
	data, err := os.ReadFile(filepath.Join(dir, "rulebook", "proof", "grid.json"))
	if err != nil {
		t.Fatalf("prove wrote no grid: %v", err)
	}
	t.Logf("TRIAL grid\n%s", data)
	var grid struct {
		Cells []struct {
			Binding string `json:"binding"`
			Tool    string `json:"tool"`
			Result  string `json:"result"`
			Reason  string `json:"reason"`
		} `json:"cells"`
	}
	if err := json.Unmarshal(data, &grid); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"go.errors.1", "go.errors.2"} {
		cells := 0
		for _, c := range grid.Cells {
			if c.Tool != "shellcheck" || !strings.HasPrefix(c.Binding, id+"#") {
				continue
			}
			cells++
			if c.Result != "pass" {
				t.Errorf("%s: %s %s", c.Binding, c.Result, c.Reason)
			}
		}
		if cells == 0 {
			t.Errorf("%s has no cell", id)
		}
	}
}
