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
// passes with the old ones. A config imported from a file is not judged, and the risk there is that nothing says so.
//
// Windows has no network block, and gragas runs an npm tool's print behind one alone. There both cases want the tool
// named as left out of the record with that reason, and no weaker line of it: the recorded off is shown on Linux alone.
func TestAProjectKeepsItsRulesAtOff(t *testing.T) {
	onHostedRunner(t)
	t.Run("shared as a package", func(t *testing.T) {
		o := projectAtOff(t, sharedPackage)
		if onWindows {
			leftOutWithNoBlock(t, o)
			return
		}
		// a comparison that did not run leaves upgrade at 0
		upgraded, code := try(o.dir, o.env, o.bin, "upgrade", "--apply")
		if code != 0 {
			t.Fatalf("upgrade ended %d\n%s", code, upgraded)
		}
		// check can end 0 over a rule it could not see, so the record itself is read
		recordsAtOff(t, o.dir, o.tool, upgraded, "go.errors.1", "go.errors.2")
		o.commit(t)

		out := checked(t, o.dir, o.env, o.bin, o.tool)
		if msg, there := out.notChecked[o.tool]; there {
			t.Errorf("check did not check %s: %s\n%s", o.tool, msg, out.text)
		}
		if out.code != 0 {
			t.Fatalf("the first check ended %d, want 0\n%s", out.code, out.text)
		}

		write(t, filepath.Join(o.dir, o.own), o.config(true, ", \"eqeqeq\": \"off\""))
		out = checked(t, o.dir, o.env, o.bin, o.tool)
		if out.code != 1 || !strings.Contains(strings.Join(out.findings, "\n"), `"rule":"go.errors.3"`) {
			t.Errorf("a later off ended %d, want 1 with a finding of go.errors.3\n%s", out.code, out.text)
		}
	})
	t.Run("imported from a file", func(t *testing.T) {
		o := projectAtOff(t, sharedFile)
		if onWindows {
			leftOutWithNoBlock(t, o)
			return
		}
		refused := `it imports "` + sharedFile + `"`

		// the plan that is only shown ends declined
		plan, code := try(o.dir, o.env, o.bin, "upgrade")
		said := strings.Join(strings.Fields(plan), " ")
		_, leftOut, there := strings.Cut(said, "Tools left out of the record of your weaker lines")
		if code != 6 || !there || !strings.Contains(leftOut, o.tool+": ") || !strings.Contains(leftOut, refused) {
			t.Errorf("the plan of upgrade ended %d, want 6 with %s left out of the record because %s\n%s", code, o.tool, refused, plan)
		}
		upgraded, code := try(o.dir, o.env, o.bin, "upgrade", "--apply")
		if code != 0 {
			t.Fatalf("upgrade ended %d\n%s", code, upgraded)
		}
		t.Logf("upgrade --apply printed:\n%s", upgraded)
		notCompared(t, o.dir, o.tool)
		o.commit(t)

		out := checked(t, o.dir, o.env, o.bin, o.tool)
		t.Logf("check printed:\n%s", out.text)
		if out.code == 0 || !strings.Contains(out.notChecked[o.tool], sharedFile) {
			t.Errorf("check ended %d and says of %s %q, want an end that is not 0 and why %s is not checked", out.code, o.tool, out.notChecked[o.tool], o.tool)
		}
	})
}

// leftOutWithNoBlock applies the upgrade and wants what is true without a network block: the tool named as left out
// with that reason, and no weaker line of it in the record.
func leftOutWithNoBlock(t *testing.T, o atOff) {
	t.Helper()
	upgraded, code := try(o.dir, o.env, o.bin, "upgrade", "--apply")
	if code != 0 {
		t.Fatalf("upgrade ended %d\n%s", code, upgraded)
	}
	// the words before these differ from one gragas to the next
	const why = "the sandbox setting is not netblock"
	said := strings.Join(strings.Fields(upgraded), " ")
	_, leftOut, there := strings.Cut(said, "Tools left out of the record of your weaker lines")
	if !there || !strings.Contains(leftOut, o.tool+": ") || !strings.Contains(leftOut, why) {
		t.Errorf("upgrade does not leave %s out of the record because %s\n%s", o.tool, why, upgraded)
	}
	recordsAtOff(t, o.dir, o.tool, upgraded)
}

// What the project's config imports its shared config by: a package in its node_modules, or a file beside it.
const (
	sharedPackage = "eslint-config-made-up-team"
	sharedFile    = "./team.config.js"
)

// atOff is a project that gragas came to, its config then wired to the built file and committed.
type atOff struct {
	dir, bin, tool, own string
	env                 []string
	config              func(wired bool, later string) string
}

func (o atOff) commit(t *testing.T) {
	t.Helper()
	run(t, o.dir, o.env, "git", "add", "-A")
	run(t, o.dir, o.env, "git", "commit", "--quiet", "-m", "the project")
	run(t, o.dir, o.env, "git", "branch", "--force", "base")
}

// projectAtOff is the project whose shared config, which it imports as from, switches no-console off, and whose own
// switches no-debugger off.
func projectAtOff(t *testing.T, from string) atOff {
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

	config := func(wired bool, later string) string {
		imports, entries := "import team from \""+from+"\";\n", "...team, "
		if wired {
			imports += "import gragas from \"./.gragas/presets/eslint/eslint.config.mjs\";\n"
			entries = "...gragas, " + entries
		}
		return imports + "export default [" + entries + "{ rules: { \"no-debugger\": \"off\"" + later + " } }];\n"
	}
	dir, home := owned(t), owned(t)
	const shared = "export default [{ rules: { \"no-console\": \"off\" } }];\n"
	files := map[string]string{
		"go.mod":       "module example.invalid/project\n\ngo 1.25\n",
		"main.go":      "package main\n\nfunc main() {}\n",
		c.source:       c.text,
		c.own:          config(false, ""),
		"package.json": `{"name":"example","private":true,"type":"module"}` + "\n",
		".gitignore":   "node_modules/\n",
	}
	if from == sharedFile {
		files[sharedFile] = shared
	}
	for name, text := range files {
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
	// after the tool's install, which would take out a package that package.json does not name
	if from == sharedPackage {
		in := filepath.Join(dir, "node_modules", sharedPackage)
		write(t, filepath.Join(in, "package.json"), `{"name":"`+sharedPackage+`","version":"1.0.0","type":"module","exports":"./index.js"}`+"\n")
		write(t, filepath.Join(in, "index.js"), shared)
	}
	o := atOff{dir: dir, bin: bin, tool: tool, own: c.own, env: env, config: config}
	o.commit(t)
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
	o.commit(t)
	return o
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

// notCompared fails where the record says that tool's config was compared: a row that names it, or a line of it.
func notCompared(t *testing.T, dir, tool string) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, ".gragas", "baseline.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for line := range strings.Lines(string(data)) {
		var row struct{ Kind, Tool string }
		if err := json.Unmarshal([]byte(line), &row); err != nil {
			t.Fatalf("a line of the record is no JSON: %v\n%s", err, data)
		}
		if row.Tool == tool && (row.Kind == "tool" || row.Kind == "weaker" || row.Kind == "weaker-value") {
			t.Errorf("the record says %s was compared\n%s", tool, data)
		}
	}
}
