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

const (
	biomeVersion = "2.6.12"
	complexRule  = "complexity/noExcessiveCognitiveComplexity"
	// ownLinesAt is the project's own file, whose lines hold a named file to a higher number.
	ownLinesAt = ".gragas/presets/biome/project.json"
	recorded   = "it is recorded in "
)

var biomeBound = []binding{{key: complexRule, value: "20"}, {key: "suspicious/noDebugger"}}

// biomeWant is what Biome's row wants here: on Windows no Biome is named, so the tool is not ready.
func biomeWant() outcome {
	if onWindows {
		return notReady
	}
	return read
}

// biomeSettings is a settings file whose tools file names a Biome installed outside the project, with no script of any
// package run: gragas takes no tool below the project.
func biomeSettings(t *testing.T, sandbox string) string {
	t.Helper()
	dir := owned(t)
	run(t, dir, childEnv(), "npm", "install", "--prefix", dir, "--save-exact", "--ignore-scripts", "--before=2026-12-26",
		"--no-audit", "--no-fund", "@biomejs/biome@"+biomeVersion)
	tools := filepath.Join(dir, "tools.json")
	writeJSON(t, tools, map[string]any{"version": 1, "tools": map[string]string{
		"biome@" + biomeVersion: filepath.Join(dir, "node_modules", "@biomejs", "biome", "bin", "biome"),
	}})
	name := filepath.Join(dir, "settings.json")
	writeJSON(t, name, map[string]any{"version": 1, "sandbox": sandbox, "tools": tools})
	return name
}

// ownLinesFile is a project's own file that holds src/a.ts to number.
func ownLinesFile(number string) string {
	return "{\"exemptions\": [\n  {\"path\": \"src/a.ts\",\n   \"number\": " + number +
		",\n   \"reason\": \"why\", \"exit\": \"o/r#1\", \"owner\": \"who\", \"expires\": \"2999-01-31\"}\n]}\n"
}

// naming is the findings of r that hold part.
func naming(r result, part string) []string {
	return slices.DeleteFunc(slices.Clone(r.findings), func(f string) bool { return !strings.Contains(f, part) })
}

// TestCheckHoldsBiomesRunLineAndOwnLines. Risk: check does not take the run line as the command CI runs, or a line of
// the project's own file that raises a number is not named, or a raised number passes as the recorded line.
func TestCheckHoldsBiomesRunLineAndOwnLines(t *testing.T) {
	onHostedRunner(t)
	if onWindows {
		t.Log("no Biome is named on Windows, so nothing of it is held here")
		return
	}
	// check() reads the project as it stands at its end; dir, env and bin are kept to change it and read again.
	var dir string
	var env []string
	var bin string
	p := project{
		name: "biome own lines", plugin: "biome", want: read, ownLines: true, compared: true, glob: "**/*.ts",
		met: "go.errors.1", missed: "go.errors.2", bound: biomeBound,
		files: map[string]string{
			"package.json": `{"name":"example","private":true}` + "\n",
			"src/a.ts":     "export const one = 1;\n",
			ownLinesAt:     ownLinesFile("34"),
		},
		kept: func(d string, e []string, b string) { dir, env, bin = d, e, b },
	}
	out := check(t, p, bundle(t, p.plugin))
	t.Logf("as recorded, check ended %d\n%s", out.code, out.text)
	if msg, there := out.notChecked["biome"]; there {
		t.Fatalf("Biome is not checked: %s", msg)
	}
	own := naming(out, ownLinesAt)
	if len(own) == 0 || slices.ContainsFunc(own, func(f string) bool { return !strings.Contains(f, recorded) }) {
		t.Errorf("want the line of %s named, and as recorded: %q", ownLinesAt, own)
	}
	if out.code != 0 {
		t.Errorf("check ended %d on the recorded line, want 0", out.code)
	}
	commit := func(message string) {
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", message)
	}

	// A workflow without the run line shows what check says where CI does not run Biome.
	ci := filepath.Join(dir, ".github", "workflows", "ci.yml")
	held, err := os.ReadFile(ci)
	if err != nil {
		t.Fatal(err)
	}
	write(t, ci, "on:\n  pull_request:\njobs:\n  gate:\n    runs-on: ubuntu-latest\n    steps:\n      - run: gragas check --ci\n")
	commit("no run line")
	without := checked(t, dir, env, bin, "biome")
	t.Logf("with no run line, check ended %d\n%s", without.code, without.text)
	added := slices.DeleteFunc(naming(without, "biome"), func(f string) bool { return slices.Contains(out.findings, f) })
	if len(added) == 0 {
		t.Errorf("a workflow with no run line adds no finding that names biome, so nothing shows the line was taken")
	}
	write(t, ci, string(held))

	write(t, filepath.Join(dir, filepath.FromSlash(ownLinesAt)), ownLinesFile("35"))
	commit("a raised number")
	raised := checked(t, dir, env, bin, "biome")
	t.Logf("with a raised number, check ended %d\n%s", raised.code, raised.text)
	if !slices.ContainsFunc(naming(raised, ownLinesAt), func(f string) bool { return !strings.Contains(f, recorded) }) || raised.code == 0 {
		t.Errorf("want the raised number red: ended %d, %q", raised.code, naming(raised, ownLinesAt))
	}
}

// TestProveBiomesPair. Risk: the built config that `gragas prove` writes from a rule's entry does not fail its bad
// example, or fails its good one.
func TestProveBiomesPair(t *testing.T) {
	onHostedRunner(t)
	if onWindows {
		t.Log("no Biome is named on Windows, so no pair is run here")
		return
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	env := append(freshHome(owned(t)), "GRAGAS_GIT="+git,
		"GIT_AUTHOR_NAME=test", "GIT_AUTHOR_EMAIL=test@example.invalid",
		"GIT_COMMITTER_NAME=test", "GIT_COMMITTER_EMAIL=test@example.invalid")
	dir := owned(t)
	from, err := filepath.Abs(bundle(t, "biome"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)
	files := tables(project{bound: []binding{}}, "biome", "source")
	files["rulebook/lang/go/rules/errors.jsonl"] = `{"id":"go.errors.1","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
		`"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],"pairs":[{"number":1,"target":"source"}],` +
		`"bindings":[{"tool":"biome","target":"source","entry":"` + complexRule + `","value":20,"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"src/a.ts"}]}` + "\n"
	files["rulebook/pairs/go.errors.1/1/good.ts"] = "export function one(a: boolean): number {\n  return a ? 1 : 0;\n}\n"
	// Six ifs, one inside the other, count 21.
	files["rulebook/pairs/go.errors.1/1/bad.ts"] = "export function deep(a: boolean): number {\n  " +
		strings.Repeat("if (a) {\n  ", 6) + "return 1;\n  " + strings.Repeat("}\n  ", 6) + "return 0;\n}\n"
	for name, text := range files {
		write(t, filepath.Join(dir, filepath.FromSlash(name)), text)
	}
	bin := gragas(t)
	env = append(env, "GRAGAS_CONFIG="+biomeSettings(t, sandboxOf(read)), "PATH="+ownNode(t)+string(os.PathListSeparator)+os.Getenv("PATH"), "COLUMNS=10000")
	run(t, dir, env, "git", "init", "--quiet")
	run(t, dir, env, "git", "config", "user.name", "Example Person")
	run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	if err := approve(dir, dir, env, bin, from, "biome@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, dir, env, bin, "preset", "--apply")
	run(t, dir, env, "git", "add", "-A")
	run(t, dir, env, "git", "commit", "--quiet", "-m", "the small book")

	out, code := try(dir, env, bin, "prove", "--apply", "--level", "isolated", "--json")
	t.Logf("prove ended %d\n%s", code, out)
	data, err := os.ReadFile(filepath.Join(dir, "rulebook", "proof", "grid.json"))
	if err != nil {
		t.Fatalf("prove wrote no grid: %v", err)
	}
	t.Logf("grid\n%s", data)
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
	cells := 0
	for _, c := range grid.Cells {
		if c.Tool != "biome" || !strings.HasPrefix(c.Binding, "go.errors.1#") {
			continue
		}
		cells++
		if c.Result != "pass" || c.Reason != "" {
			t.Errorf("%s: %q %q, want pass", c.Binding, c.Result, c.Reason)
		}
	}
	if cells == 0 {
		t.Error("go.errors.1 has no cell")
	}
}
