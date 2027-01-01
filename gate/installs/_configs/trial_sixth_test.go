// A trial, never merged: it runs the tree's own bundles with gragas at the pin
// of gate/pins.conf, in made-up projects and a made-up rulebook.
package configs_test

import (
	"encoding/json"
	"fmt"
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

// scoped gives the small book's rules a path scope: a release hands a plugin
// the paths of a rule's scope, and the small book's rules name files alone.
func scoped(t *testing.T, files map[string]string) {
	t.Helper()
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
}

// trialRelease is releaseBook over a book a case adds to.
func trialRelease(t *testing.T, p project, tool, target, bundle, id string, manifest map[string]any, add func(*testing.T, map[string]string)) release {
	t.Helper()
	files := tables(p, tool, target)
	add(t, files)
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
	made := trialRelease(t, p, tool, target, from, p.plugin+"@"+version, manifest, scoped)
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
		out, code := check(step)
		if code != 0 {
			t.Errorf("%s: check ended %d, want 0", step, code)
		}
		if strings.Contains(out, "run.sh") {
			t.Errorf("%s: check speaks of run.sh", step)
		}
	}
	named := func(step, how string) {
		out, code := check(step)
		if code != 1 {
			t.Errorf("%s: check ended %d, want 1", step, code)
		}
		for _, want := range []string{name, "installed-file-differs", how} {
			if !strings.Contains(oneLine(out), want) {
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

	write(t, file, string(placed))
	policies, err := filepath.Glob(filepath.Join(dir, ".gragas", "presets", "conftest", "*.rego"))
	if err != nil || len(policies) == 0 {
		t.Fatalf("init placed no .rego file: %v", err)
	}
	edited := 0
	for _, policy := range policies {
		text, err := os.ReadFile(policy)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(text), `"latest"`) {
			continue
		}
		edited++
		write(t, policy, strings.Replace(string(text), `"latest"`, `"edge"`, 1))
	}
	if edited != 1 {
		t.Fatalf("%d placed policies hold the rule's word, want one of %v", edited, policies)
	}
	if _, code := check("5 policy edited"); code != 1 {
		t.Errorf("5 policy edited: check ended %d, want 1", code)
	}
}

// oneLine is a table's text with its line breaks and padding as one space.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// TestTrialSpectralPlacedCasing: a declared rule whose casing the project names
// by a place: check over the placed ruleset as placed, edited and put back.
func TestTrialSpectralPlacedCasing(t *testing.T) {
	onHostedRunner(t)
	p := project{name: "spectral", plugin: "spectral", want: read, glob: "**/*.yaml", ownLines: true,
		bound: []binding{{key: "path-casing", value: `{"given":"$.paths.*~","then":{"function":"casing"}}`,
			options: `{"type":null},"fills":{"/type":"path-casing"}`}}}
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
	write(t, filepath.Join(dir, "openapi.yaml"), "openapi: 3.0.3\ninfo:\n  title: example\n  version: 1.0.0\npaths: {}\n")
	run(t, dir, nil, "git", "init", "--quiet")
	bin := gragas(t)

	// The project's word for the place, in the pin's own shape.
	places := filepath.Join(owned(t), "places.json")
	write(t, places, `{"places":{"path-casing":"camel"}}`+"\n")
	env := append(trialEnv(t), "GRAGAS_CONFIG="+spectralSettings(t, manifest), "PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"))
	initSaid := ""
	p.initAt = func(words []string) {
		said, code := try(dir, env, bin, append(words, "--places", places, "--apply")...)
		initSaid = said
		t.Logf("TRIAL init ended %d\n%s", code, said)
		if code != 0 {
			t.Fatalf("init --places ended %d", code)
		}
	}
	made := trialRelease(t, p, tool, target, from, p.plugin+"@"+version, manifest, func(_ *testing.T, files map[string]string) {
		files["rulebook/places.jsonl"] = `{"line":"the casing of a path segment","one":true,"place_id":"path-casing","shape":"words"}` + "\n"
	})
	env = append(env, "GRAGAS_BASE_REF=base", "COLUMNS=10000")
	pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)
	doAsInitPrinted(t, dir, env, initSaid)

	const name = ".gragas/presets/spectral/spectral.yaml"
	file := filepath.Join(dir, filepath.FromSlash(name))
	placed, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("init placed no %s: %v", name, err)
	}
	t.Logf("TRIAL placed %s\n%s", name, placed)
	if !strings.Contains(string(placed), "camel") {
		t.Fatalf("the placed ruleset does not hold the project's casing")
	}
	check := func(step string, want int) string {
		out, code := try(dir, env, bin, "check")
		t.Logf("TRIAL %s: check ended %d\n%s", step, code, out)
		if code != want {
			t.Errorf("%s: check ended %d, want %d", step, code, want)
		}
		return oneLine(out)
	}
	judged := func(step, out string) {
		if strings.Contains(out, "not judged: go.errors.1") {
			t.Errorf("%s: the rule was not judged", step)
		}
	}
	judged("1 as placed", check("1 as placed", 0))
	write(t, file, strings.Replace(string(placed), "camel", "kebab", 1))
	out := check("2 casing changed", 1)
	for _, want := range []string{name, "installed-file-differs"} {
		if !strings.Contains(out, want) {
			t.Errorf("2 casing changed: check does not say %q", want)
		}
	}
	write(t, file, string(placed))
	judged("3 put back", check("3 put back", 0))
}

// doAsInitPrinted has the project do what init printed and does not write: the
// install line, run with no package's script, and the workflow file, whole. Both
// are tracked, node_modules is not.
func doAsInitPrinted(t *testing.T, dir string, env []string, said string) {
	t.Helper()
	const (
		installs = "npm install --save-dev --save-exact @stoplight/"
		whole    = "Or save .github/workflows/gragas.yml whole:"
		nodeWord = "<the version of node>"
	)
	var install []string
	var workflow strings.Builder
	in := false
	for _, line := range strings.Split(said, "\n") {
		line = strings.TrimRight(line, "\r")
		if _, words, ok := strings.Cut(line, installs); ok {
			install = strings.Fields(installs + words)
		}
		if strings.Contains(line, whole) {
			in = true
			continue
		}
		if !in {
			continue
		}
		text, ok := strings.CutPrefix(strings.TrimLeft(line, " "), "|")
		switch {
		case ok:
			workflow.WriteString(strings.TrimPrefix(text, " ") + "\n")
		case workflow.Len() > 0:
			in = false
		}
	}
	if len(install) == 0 || !strings.Contains(workflow.String(), "gragas check --ci") {
		t.Fatalf("init printed no install line of spectral or no whole workflow: %v\n%s", install, workflow.String())
	}
	node, _, code := output(t, dir, childEnv(), "node", "--version")
	if code != 0 {
		t.Fatalf("node --version ended %d", code)
	}
	write(t, filepath.Join(dir, ".gitignore"), "node_modules/\n")
	write(t, filepath.Join(dir, "package.json"), `{"name":"example","private":true}`+"\n")
	write(t, filepath.Join(dir, ".github", "workflows", "gragas.yml"),
		strings.ReplaceAll(workflow.String(), nodeWord, strings.TrimPrefix(strings.TrimSpace(string(node)), "v")))
	run(t, dir, childEnv(), install[0], append(install[1:], "--ignore-scripts", "--before=2026-12-01", "--no-audit", "--no-fund")...)
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "what init printed")
	run(t, dir, env, "git", "branch", "--force", "base")
}

// spectralSettings is a settings file with the sandbox netblock whose tools file
// names Spectral installed outside the project, at the packages of the
// manifest's install line, with no script of any package run.
func spectralSettings(t *testing.T, manifest map[string]any) string {
	t.Helper()
	dir := owned(t)
	args := []string{"install", "--prefix", dir, "--save-exact", "--ignore-scripts", "--before=2026-12-01", "--no-audit", "--no-fund"}
	wiring, _ := manifest["wiring"].(map[string]any)
	line, _ := wiring["install"].([]any)
	key := ""
	for _, word := range line {
		spec := fmt.Sprint(word)
		if !strings.HasPrefix(spec, "@stoplight/") {
			continue
		}
		args = append(args, spec)
		if v, ok := strings.CutPrefix(spec, "@stoplight/spectral-cli@"); ok {
			key = "spectral@" + v
		}
	}
	if key == "" {
		t.Fatalf("the install line names no spectral-cli: %v", line)
	}
	run(t, dir, childEnv(), "npm", args...)
	tools := filepath.Join(dir, "tools.json")
	writeJSON(t, tools, map[string]any{"version": 1, "tools": map[string]string{
		key: filepath.Join(dir, "node_modules", "@stoplight", "spectral-cli", "dist", "index.js"),
	}})
	name := filepath.Join(dir, "settings.json")
	writeJSON(t, name, map[string]any{"version": 1, "sandbox": "netblock", "tools": tools})
	return name
}
