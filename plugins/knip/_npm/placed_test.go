// This test is a member of the Taskfile's plugins-pnpm: it needs node with npm and the npm registry, so go-tests does
// not run it (the folder's leading underscore keeps it out of `./...`). HOME and the npm cache are in the test's own
// temp folder. The built script and config are those of the committed build cases, which TestCases holds to what build
// writes. The cases that run knip turn `files` and `exports` on in the config, which those cases' rules leave off.

package npmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

const presets = ".gragas/presets/knip/"

type world struct {
	t         *testing.T
	dir, home string
}

// run runs a program in dir with a home of its own. A program that could not start fails the test, never skips it.
func (w *world) run(program string, args ...string) (int, string) {
	w.t.Helper()
	path, err := exec.LookPath(program)
	if err != nil {
		w.t.Fatalf("%s could not run: %v: the test needs node with npm", program, err)
	}
	env := testkit.ChildEnv(w.t)
	env.Set(testkit.Home, w.home)
	own := env.Environ("PATH="+os.Getenv("PATH"), "npm_config_cache="+filepath.Join(w.home, "cache"))
	r := testkit.Program(path).Dir(w.dir).Env(own...).Run(args...)
	if r.Code < 0 {
		w.t.Fatalf("%s could not run: %s", program, r.Stderr)
	}
	return r.Code, r.Out()
}

func (w *world) write(name, data string) {
	w.t.Helper()
	file := filepath.Join(w.dir, name)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(data), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func read(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// built are the files of a committed build case.
func built(t *testing.T, name string) map[string]string {
	t.Helper()
	var answer struct {
		OK struct {
			Files []struct{ Path, Text string }
		}
	}
	if err := json.Unmarshal(read(t, filepath.Join(trialCases("4.0.0"), name, "response.json")), &answer); err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	for _, f := range answer.OK.Files {
		out[f.Path] = f.Text
	}
	return out
}

// TestTheProductionRunReadsAProject: one made-up project, changed case by case, checked by the built script and the
// locked knip.
func TestTheProductionRunReadsAProject(t *testing.T) {
	install := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		install.write(name, string(read(t, filepath.Join(trialLock("knip"), name))))
	}
	if code, out := install.run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	modules := filepath.Join(install.dir, "node_modules")

	files := built(t, "58-build")
	config := files["knip.json"]
	for _, key := range []string{`"exports":`, `"files":`} {
		if !strings.Contains(config, key+`"off"`) {
			t.Fatalf("no %s\"off\" to turn on in %s", key, config)
		}
		config = strings.Replace(config, key+`"off"`, key+`"error"`, 1)
	}
	// The script of a project that does not ask for the run, as another build case writes it.
	plain := built(t, "30-build")["run.mjs"]

	const (
		index = "import { used } from './a'\nconsole.log(used)\n"
		a     = "export const used = 1\n"
		// A package the lock installs. knip never reports typescript or itself.
		dev = `{"devDependencies":{"picomatch":"4.0.7"}}` + "\n"
	)
	// The test file is an entry of the usual run alone: it has no `!`.
	config = strings.Replace(config, `"src/index.ts!"`, `"src/index.ts!","test/*.test.ts"`, 1)
	good := map[string]string{"src/index.ts": index, "src/a.ts": a, "test/a.test.ts": "import { used } from '../src/a'\nconsole.log(used)\n"}
	exportOnly := map[string]string{"src/a.ts": a + "export const onlyTests = 2\n", "test/a.test.ts": "import { onlyTests } from '../src/a'\nconsole.log(onlyTests)\n"}
	fileOnly := map[string]string{"src/b.ts": "export const b = 1\n", "test/a.test.ts": "import { b } from '../src/b'\nconsole.log(b)\n"}
	devImport := map[string]string{"src/a.ts": "import picomatch from 'picomatch'\nexport const used = picomatch.isMatch('a', 'a')\n", "package.json": dev}

	for name, c := range map[string]struct {
		change []map[string]string
		plain  bool
		green  bool
		usual  bool // the usual run ends with 0
		says   string
	}{
		"none of the three":                      {green: true, usual: true},
		"an export nothing uses, red in both":    {change: []map[string]string{{"src/a.ts": a + "export const planted = 2\n"}}, says: "planted"},
		"an export only a test uses":             {change: []map[string]string{exportOnly}, usual: true, says: "onlyTests"},
		"a file only a test uses":                {change: []map[string]string{fileOnly}, usual: true, says: "src/b.ts"},
		"a product file imports a dev package":   {change: []map[string]string{devImport}, usual: true, says: "picomatch"},
		"all three, and the run not asked for":   {change: []map[string]string{exportOnly, devImport, {"src/b.ts": "export const b = 1\n", "test/b.test.ts": "import { b } from '../src/b'\nconsole.log(b)\n"}}, plain: true, green: true, usual: true},
		"the usual run red and the second green": {change: []map[string]string{{"package.json": dev}}, says: "picomatch"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: install.home}
			script := files["run.mjs"]
			if c.plain {
				script = plain
			}
			w.write(presets+"knip.json", config)
			w.write(presets+"run.mjs", script)
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			project := map[string]string{"package.json": "{}\n"}
			for file, text := range good {
				project[file] = text
			}
			for _, change := range c.change {
				for file, text := range change {
					project[file] = text
				}
			}
			for file, text := range project {
				w.write(file, text)
			}
			code, out := w.run("node", presets+"run.mjs", "--config", presets+"knip.json")
			t.Logf("exit %d:\n%s", code, out)
			if strings.HasSuffix(name, "red in both") && !strings.Contains(out, "error: the production run ended") {
				t.Errorf("want both runs red:\n%s", out)
			}
			usual := !strings.Contains(out, "error: the run ended")
			second := strings.Contains(out, "knip: the production run")
			if (code == 0) != c.green || usual != c.usual || second == c.plain || !strings.Contains(out, c.says) {
				t.Errorf("exit %d, want green %v, the usual run green %v, a second run %v and %q in:\n%s", code, c.green, c.usual, !c.plain, c.says, out)
			}
		})
	}
}

// TestTheScriptsWePlaceAreNoUnusedFiles: a project that writes no entry and no project, so that knip reads every file,
// the placed script among them. The two cases without the key show what it is there for.
func TestTheScriptsWePlaceAreNoUnusedFiles(t *testing.T) {
	install := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		install.write(name, string(read(t, filepath.Join(trialLock("knip"), name))))
	}
	if code, out := install.run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	modules := filepath.Join(install.dir, "node_modules")

	production := built(t, "58-build")
	var config map[string]any
	if err := json.Unmarshal([]byte(production["knip.json"]), &config); err != nil {
		t.Fatal(err)
	}
	delete(config, "entry")
	delete(config, "project")
	config["rules"].(map[string]any)["files"] = "error"
	if config["ignoreIssues"] == nil {
		t.Fatalf("the built file has no ignoreIssues: %v", config)
	}
	const line = "on: push\njobs:\n  knip:\n    runs-on: ubuntu-latest\n    steps:\n      - run: node .gragas/presets/knip/run.mjs --config .gragas/presets/knip/knip.json\n"
	plain := built(t, "30-build")["run.mjs"]

	for name, c := range map[string]struct {
		workflow, production, unused, without bool
	}{
		"our line in a workflow, the production run":       {workflow: true, production: true},
		"no workflow, the usual run alone":                 {},
		"an unused file of the project's":                  {production: true, unused: true},
		"without the key, our line and the production run": {workflow: true, production: true, without: true},
		"without the key, no workflow":                     {without: true},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: install.home}
			cfg := map[string]any{}
			for k, v := range config {
				if k != "ignoreIssues" || !c.without {
					cfg[k] = v
				}
			}
			data, err := json.Marshal(cfg)
			if err != nil {
				t.Fatal(err)
			}
			script := plain
			if c.production {
				script = production["run.mjs"]
			}
			w.write(presets+"knip.json", string(data))
			w.write(presets+"run.mjs", script)
			testkit.Link(t, modules, filepath.Join(w.dir, "node_modules"))
			w.write("package.json", "{}\n")
			w.write("src/index.ts", "import { used } from './a'\nconsole.log(used)\n")
			w.write("src/a.ts", "export const used = 1\n")
			if c.workflow {
				w.write(".github/workflows/ci.yml", line)
			}
			if c.unused {
				w.write("src/unused.ts", "export const b = 1\n")
			}
			code, out := w.run("node", presets+"run.mjs", "--config", presets+"knip.json")
			green := !c.unused && !c.without
			named := strings.Contains(out, "presets/knip/run.mjs")
			if (code == 0) != green || named != c.without {
				t.Errorf("exit %d, want green %v and the placed script named %v in:\n%s", code, green, c.without, out)
			}
			if c.unused && (!strings.Contains(out, "src/unused.ts") || !strings.Contains(out, "error: the run ended") || !strings.Contains(out, "error: the production run ended")) {
				t.Errorf("want both runs red on src/unused.ts:\n%s", out)
			}
		})
	}
}

// TestTheScriptTakesItsWordsAlone: the run line names the config, and the script is red on any other words, before it
// looks for knip.
func TestTheScriptTakesItsWordsAlone(t *testing.T) {
	files := built(t, "58-build")
	for name, words := range map[string][]string{
		"no word":                 {},
		"a missing path":          {"--config"},
		"another word":            {"--config-path", presets + "knip.json"},
		"another path":            {"--config", "knip.json"},
		"a word behind the right": {"--config", presets + "knip.json", "--fix"},
	} {
		t.Run(name, func(t *testing.T) {
			w := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
			for file, text := range files {
				w.write(presets+file, text)
			}
			code, out := w.run("node", append([]string{presets + "run.mjs"}, words...)...)
			if code == 0 || !strings.Contains(out, "the words are --config") {
				t.Errorf("exit %d:\n%s", code, out)
			}
		})
	}
}

// trialCases and trialLock are where the built files and the lock of the release on trial stand.
func trialCases(bundle string) string {
	if dir := os.Getenv("TRIAL_CASES"); dir != "" {
		return dir
	}
	return filepath.Join("..", bundle, "testdata", "cases")
}

func trialLock(tool string) string {
	if dir := os.Getenv("TRIAL_LOCK"); dir != "" {
		return dir
	}
	return filepath.Join("..", "..", "..", "tools", tool)
}

// TestTrialInstallsTheReleaseAsked: the lock installs the release the built files were written for.
func TestTrialInstallsTheReleaseAsked(t *testing.T) {
	install := &world{t: t, dir: testkit.TempDir(t), home: testkit.TempDir(t)}
	for _, name := range []string{"package.json", "package-lock.json"} {
		install.write(name, string(read(t, filepath.Join(trialLock("knip"), name))))
	}
	if code, out := install.run("npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	var installed struct{ Version string }
	if err := json.Unmarshal(read(t, filepath.Join(install.dir, "node_modules", filepath.FromSlash("knip"), "package.json")), &installed); err != nil {
		t.Fatal(err)
	}
	if installed.Version != os.Getenv("TRIAL_VERSION") {
		t.Fatalf("installed %q, want %q", installed.Version, os.Getenv("TRIAL_VERSION"))
	}
	t.Logf("installed knip %s", installed.Version)
}
