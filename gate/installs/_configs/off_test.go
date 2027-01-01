package configs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestAProjectKeepsItsRulesAtOff. Risk: a project that switched a rule off before gragas came, in its own config or in
// one it shares, has no line that records it, so check is red on the day gragas comes, or a rule switched off later
// passes with the old ones.
func TestAProjectKeepsItsRulesAtOff(t *testing.T) {
	onHostedRunner(t)
	c := keptCases[0]
	bundleDir := bundle(t, c.plugin)
	manifest := readManifest(t, bundleDir)
	tool, _ := manifest["tool"].(string)
	version, _ := manifest["version"].(string)
	targets, _ := manifest["targets"].([]any)
	wiring, _ := manifest["wiring"].(map[string]any)
	install, _ := wiring["install"].([]any)
	if tool == "" || version == "" || len(targets) == 0 || len(install) == 0 {
		t.Fatalf("the manifest of %s names no tool, version, target or install line", c.plugin)
	}
	abs, err := filepath.Abs(bundleDir)
	if err != nil {
		t.Fatal(err)
	}
	p := project{name: c.name, plugin: c.plugin, glob: c.glob, ownLines: true,
		// the shared config's rule names no files, so no glob of its own says where it holds
		bound: []binding{{key: "no-console", noFiles: true}, {key: "no-debugger"}, {key: "eqeqeq"}}}
	made, err := released(p, tool, fmtTarget(targets[0]), abs, c.plugin+"@"+version, manifest)
	if err != nil {
		t.Fatal(err)
	}

	// no-console is off in the config the project shares, no-debugger in its own.
	config := func(wired bool, later string) string {
		imports, entries := "import team from \"./team.config.js\";\n", "...team, "
		if wired {
			imports += "import gragas from \"./.gragas/presets/eslint/eslint.config.mjs\";\n"
			entries = "...gragas, " + entries
		}
		return imports + "export default [" + entries + "{ rules: { \"no-debugger\": \"off\"" + later + " } }];\n"
	}
	dir, home := owned(t), owned(t)
	for name, text := range map[string]string{
		"go.mod":         "module example.invalid/project\n\ngo 1.25\n",
		"main.go":        "package main\n\nfunc main() {}\n",
		c.source:         c.text,
		c.own:            config(false, ""),
		"team.config.js": "export default [{ rules: { \"no-console\": \"off\" } }];\n",
		"package.json":   `{"name":"example","private":true,"type":"module"}` + "\n",
		".gitignore":     "node_modules/\n",
	} {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	run(t, dir, nil, "git", "init", "--quiet")
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(freshHome(home), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid",
		"GRAGAS_BASE_REF=base", "COLUMNS=10000")
	env = append(env, toolEnv(t, c, bundleDir, dir, tool, install)...)
	bin := gragas(t)
	commit := func() {
		t.Helper()
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", "the project")
		run(t, dir, env, "git", "branch", "--force", "base")
	}
	commit()

	// the next step is named by the init that follows the approval: the plan before it compares nothing
	var said string
	p.initAt = func(words []string) {
		out, code := try(dir, env, bin, append(words, "--apply")...)
		if code != 0 {
			t.Fatalf("init ended %d\n%s", code, out)
		}
		said = out
	}
	pinRelease(t, dir, dir, env, bin, made, p, tool, manifest)
	said = strings.Join(strings.Fields(said), " ")
	if next := "type gragas upgrade: it runs " + tool + " and records your lines that are weaker than a rule"; !strings.Contains(said, next) {
		t.Fatalf("init, after the approval, does not say %q\n%s", next, said)
	}
	write(t, filepath.Join(dir, c.own), config(true, ""))
	commit()
	// a comparison that did not run leaves upgrade at 0 and says why in what it prints
	upgraded, code := try(dir, env, bin, "upgrade", "--apply")
	if code != 0 {
		t.Fatalf("upgrade ended %d\n%s", code, upgraded)
	}
	// check can end 0 over a rule it could not see, so the record itself is read
	recordsAtOff(t, dir, tool, upgraded, "go.errors.1", "go.errors.2")
	commit()

	out := checked(t, dir, env, bin, tool)
	if msg, there := out.notChecked[tool]; there {
		t.Errorf("check did not check %s: %s\n%s", tool, msg, out.text)
	}
	if out.code != 0 {
		t.Fatalf("the first check ended %d, want 0\n%s", out.code, out.text)
	}

	write(t, filepath.Join(dir, c.own), config(true, ", \"eqeqeq\": \"off\""))
	out = checked(t, dir, env, bin, tool)
	if out.code != 1 || !strings.Contains(strings.Join(out.findings, "\n"), `"rule":"go.errors.3"`) {
		t.Errorf("a later off ended %d, want 1 with a finding of go.errors.3\n%s", out.code, out.text)
	}
}

// recordsAtOff fails unless the record holds one weaker line at off for each of rules, and none of another rule.
// upgraded is what the upgrade that wrote it printed.
func recordsAtOff(t *testing.T, dir, tool, upgraded string, rules ...string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".gragas", "baseline.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var recorded []string
	for line := range strings.Lines(string(data)) {
		var row struct{ Kind, Tool, Rule, Theirs string }
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("a line of the record is no JSON: %v\n%s", err, data)
		}
		if row.Tool != tool || row.Kind != "weaker" && row.Kind != "weaker-value" {
			continue
		}
		var theirs struct{ Severity string }
		if err := json.Unmarshal([]byte(row.Theirs), &theirs); err != nil || theirs.Severity != "off" {
			t.Errorf("the line of %s does not record it at off: %s", row.Rule, row.Theirs)
		}
		recorded = append(recorded, row.Rule)
	}
	slices.Sort(recorded)
	if !slices.Equal(recorded, rules) {
		t.Fatalf("the record holds weaker lines of %q, want one each of %q\n%s\nupgrade printed:\n%s", recorded, rules, data, upgraded)
	}
}
