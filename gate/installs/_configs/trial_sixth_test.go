// A trial, never merged: it runs the tree's own bundles with gragas at the pin
// of gate/pins.conf, in made-up projects and a made-up rulebook.
package configs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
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

// TestTrialProveConftest: four rules run through `gragas prove`. Two have a good
// and a bad example; one names an example the run line leaves out, and one an
// example that can't be read, and neither of those may pass.
func TestTrialProveConftest(t *testing.T) {
	onHostedRunner(t)
	program, err := installed("conftest")()
	if err != nil {
		t.Fatal(err)
	}
	env := trialEnv(t)
	dir := owned(t)
	from, err := filepath.Abs(bundle(t, "conftest"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)

	rule := func(n, key, path string) string {
		rego, err := json.Marshal("package gragas." + key + "\n\nimport rego.v1\n\ndeny contains {\"msg\": \"" + key +
			"\", \"file\": f.path} if {\n\tsome f in input\n\tf.contents." + key + "\n}\n")
		if err != nil {
			t.Fatal(err)
		}
		return `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"scopes":["s-1"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"pairs":[{"number":1,"target":"config"}],"bindings":[{"tool":"conftest","target":"config","entry":"` + key + `",` +
			`"options":{"rego":` + string(rego) + `},"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"` + path + `"}]}` + "\n"
	}
	files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", scoped: true}}}, "conftest", "config")
	files["rulebook/lang/go/rules/errors.jsonl"] = rule("1", "one", "config.json") + rule("2", "two", "deep/other.json") +
		rule("3", "three", "notes.toml") + rule("4", "four", "broken.json")
	for n, pair := range map[string][2]string{
		"1/1/good.json": {`{"one":false}`}, "1/1/bad.json": {`{"one":true}`},
		"2/1/good.json": {`{"two":false}`}, "2/1/bad.json": {`{"two":true}`},
		"3/1/good.toml": {`three = false`}, "3/1/bad.toml": {`three = true`},
		"4/1/good.json": {`{"four":`}, "4/1/bad.json": {`{"four":true}`},
	} {
		files["rulebook/pairs/go.errors."+n] = pair[0] + "\n"
	}
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}

	bin := gragas(t)
	env = append(env, "GRAGAS_CONFIG="+toolSettings(t, "conftest@0.71.1", program, sandboxOf(read)), "COLUMNS=10000")
	run(t, dir, env, "git", "init", "--quiet")
	run(t, dir, env, "git", "config", "user.name", "Example Person")
	run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(dir, dir, env, bin, from, "conftest@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the small book")

	out, code := try(dir, env, bin, "prove", "--apply", "--level", "isolated", "--json")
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
	// 3 and 4 check nothing, so their cells are "did not run", never a plain fail.
	for id, want := range map[string]string{"go.errors.1": "pass", "go.errors.2": "pass", "go.errors.3": "not run: tool failed", "go.errors.4": "not run: tool failed"} {
		cells := 0
		for _, c := range grid.Cells {
			if c.Tool != "conftest" || !strings.HasPrefix(c.Binding, id+"#") {
				continue
			}
			cells++
			t.Logf("TRIAL cell %s: %s %s", c.Binding, c.Result, c.Reason)
			got := c.Result
			if c.Reason != "" {
				got += ": " + c.Reason
			}
			if got != want {
				t.Errorf("%s: %q, want %q", c.Binding, got, want)
			}
		}
		if cells == 0 {
			t.Errorf("%s has no cell", id)
		}
	}
}

// TestTrialProveConftestKinds: one rule of each kind of policy in one book, so that
// one run holds them all: plain, lines, licence list, report and today.
func TestTrialProveConftestKinds(t *testing.T) {
	onHostedRunner(t)
	program, err := installed("conftest")()
	if err != nil {
		t.Fatal(err)
	}
	env := trialEnv(t)
	dir := owned(t)
	from, err := filepath.Abs(bundle(t, "conftest"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)

	of := func(suffix string) string {
		return "some f in input\n\tendswith(f.path, \"/" + suffix + "\")\n\t"
	}
	kinds := []struct {
		key, path, asks, body, good, bad string
	}{
		{"plain", "config.json", "", "some f in input\n\tf.contents.plain\n\tat := f.path", `{"plain":false}`, `{"plain":true}`},
		{"words", "notes.txt", `,"read":"lines"`, of("gragas-text.json") + "contains(f.contents.contents, \"forbidden\")\n\tat := f.contents.path", "allowed", "forbidden"},
		{"licences", "pnpm-licences.json", `,"list":"pnpm-licences"`, of("pnpm-licences.json") + "f.contents[\"GPL-3.0\"]\n\tat := f.path", `{"MIT":[]}`, `{"GPL-3.0":[]}`},
		{"report", "report-go.json", `,"report":"go"`, of("report-go.json") + "f.contents.Action == \"fail\"\n\tat := f.path", `[{"Action":"pass"}]`, `[{"Action":"fail"}]`},
		{"dated", "today.json", `,"today":true`, of("today.json") + "f.contents.today > \"2000-01-01\"\n\tat := f.path", `{"today":"1999-01-01"}`, `{"today":"2001-01-01"}`},
	}
	files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", scoped: true}}}, "conftest", "config")
	rules := ""
	for i, k := range kinds {
		n := strconv.Itoa(i + 1)
		rego, err := json.Marshal("package gragas." + k.key + "\n\nimport rego.v1\n\ndeny contains {\"msg\": \"" + k.key +
			"\", \"file\": at} if {\n\t" + k.body + "\n}\n")
		if err != nil {
			t.Fatal(err)
		}
		rules += `{"id":"go.errors.` + n + `","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
			`"scopes":["s-1"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"pairs":[{"number":1,"target":"config"}],"bindings":[{"tool":"conftest","target":"config","entry":"` + k.key + `",` +
			`"options":{"rego":` + string(rego) + k.asks + `},"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"` + k.path + `"}]}` + "\n"
		ext := filepath.Ext(k.path)
		files["rulebook/pairs/go.errors."+n+"/1/good"+ext] = k.good + "\n"
		files["rulebook/pairs/go.errors."+n+"/1/bad"+ext] = k.bad + "\n"
	}
	files["rulebook/lang/go/rules/errors.jsonl"] = rules
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}

	bin := gragas(t)
	env = append(env, "GRAGAS_CONFIG="+toolSettings(t, "conftest@0.71.1", program, sandboxOf(read)), "COLUMNS=10000")
	run(t, dir, env, "git", "init", "--quiet")
	run(t, dir, env, "git", "config", "user.name", "Example Person")
	run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(dir, dir, env, bin, from, "conftest@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the book of every kind")

	out, code := try(dir, env, bin, "prove", "--apply", "--level", "isolated", "--json")
	t.Logf("TRIAL kinds prove ended %d\n%s", code, out)
	data, err := os.ReadFile(filepath.Join(dir, "rulebook", "proof", "grid.json"))
	if err != nil {
		t.Fatalf("prove wrote no grid: %v", err)
	}
	t.Logf("TRIAL kinds grid\n%s", data)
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
	for i, k := range kinds {
		id := "go.errors." + strconv.Itoa(i+1)
		cells := 0
		for _, c := range grid.Cells {
			if c.Tool != "conftest" || !strings.HasPrefix(c.Binding, id+"#") {
				continue
			}
			cells++
			t.Logf("TRIAL kinds cell %s %s: %s %s", k.key, c.Binding, c.Result, c.Reason)
			if c.Result != "pass" || c.Reason != "" {
				t.Errorf("%s %s: %q %q, want pass", k.key, c.Binding, c.Result, c.Reason)
			}
		}
		if cells == 0 {
			t.Errorf("%s has no cell", id)
		}
	}
}

// TestTrialProveConftestManyLines: seventeen rules that read lines, more examples in one batch than a round reads one
// by one, nine of them at the root and eight in a folder.
func TestTrialProveConftestManyLines(t *testing.T) {
	onHostedRunner(t)
	program, err := installed("conftest")()
	if err != nil {
		t.Fatal(err)
	}
	env := trialEnv(t)
	dir := owned(t)
	from, err := filepath.Abs(bundle(t, "conftest"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)

	files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", scoped: true}}}, "conftest", "config")
	rules := ""
	const many = 17
	for i := 1; i <= many; i++ {
		n := strconv.Itoa(i)
		key, path := "words"+strconv.Itoa(100+i), "notes"+n+".txt"
		if i > 9 {
			path = "deep/" + path
		}
		rego, err := json.Marshal("package gragas." + key + "\n\nimport rego.v1\n\ndeny contains {\"msg\": \"" + key +
			"\", \"file\": at} if {\n\tsome f in input\n\tendswith(f.path, \"/gragas-text.json\")\n\tcontains(f.contents.contents, \"forbidden-" +
			key + "\")\n\tat := f.contents.path\n}\n")
		if err != nil {
			t.Fatal(err)
		}
		rules += `{"id":"go.errors.` + n + `","statement":"Hold the word.","strength":"must","status":"active","origin":"authored",` +
			`"scopes":["s-1"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
			`"pairs":[{"number":1,"target":"config"}],"bindings":[{"tool":"conftest","target":"config","entry":"` + key + `",` +
			`"options":{"rego":` + string(rego) + `,"read":"lines"},"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"` + path + `"}]}` + "\n"
		files["rulebook/pairs/go.errors."+n+"/1/good.txt"] = "allowed\n"
		files["rulebook/pairs/go.errors."+n+"/1/bad.txt"] = "forbidden-" + key + "\n"
	}
	files["rulebook/lang/go/rules/errors.jsonl"] = rules
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}

	bin := gragas(t)
	env = append(env, "GRAGAS_CONFIG="+toolSettings(t, "conftest@0.71.1", program, sandboxOf(read)), "COLUMNS=10000")
	run(t, dir, env, "git", "init", "--quiet")
	run(t, dir, env, "git", "config", "user.name", "Example Person")
	run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(dir, dir, env, bin, from, "conftest@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the book of many rules")

	out, code := try(dir, env, bin, "prove", "--apply", "--level", "isolated", "--json")
	t.Logf("TRIAL many prove ended %d\n%s", code, out)
	data, err := os.ReadFile(filepath.Join(dir, "rulebook", "proof", "grid.json"))
	if err != nil {
		t.Fatalf("prove wrote no grid: %v", err)
	}
	t.Logf("TRIAL many grid\n%s", data)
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
	for i := 1; i <= many; i++ {
		id := "go.errors." + strconv.Itoa(i)
		cells := 0
		for _, c := range grid.Cells {
			if c.Tool != "conftest" || !strings.HasPrefix(c.Binding, id+"#") {
				continue
			}
			cells++
			t.Logf("TRIAL many cell %s: %s %s", c.Binding, c.Result, c.Reason)
			if c.Result != "pass" || c.Reason != "" {
				t.Errorf("%s: %q %q, want pass", c.Binding, c.Result, c.Reason)
			}
		}
		if cells == 0 {
			t.Errorf("%s has no cell", id)
		}
	}
}
