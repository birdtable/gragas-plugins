// A trial, never merged: it runs the tree's own Conftest bundle with gragas, in
// a made-up project and a made-up rulebook.
package configs_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestTrialProveConftestFolders: a rule whose examples are folders, run through
// `gragas prove`: a list of exemptions beside today.json, and a Go report beside
// package.json. The bad folder is red and the good one clean.
func TestTrialProveConftestFolders(t *testing.T) {
	onHostedRunner(t)
	program, err := installed("conftest")()
	if err != nil {
		t.Fatal(err)
	}
	from, err := filepath.Abs(bundle(t, "conftest"))
	if err != nil {
		t.Fatal(err)
	}
	version, _ := readManifest(t, from)["version"].(string)
	policies := filepath.Join(filepath.Dir(from), "testdata", "reports")
	bin := gragas(t)

	for _, k := range []struct {
		key, asks, at string
		good, bad     map[string]string
	}{
		{
			"exemption_dates", `,"today":true`, "exemptions.json",
			map[string]string{"exemptions.json": `[{"rule":"r.1","until":"2999-12-31"}]`, "today.json": `{"today":"2027-01-02"}`},
			map[string]string{"exemptions.json": `[{"rule":"r.1","until":"2000-01-01"}]`, "today.json": `{"today":"2027-01-02"}`},
		},
		{
			"tests_go", `,"report":"go"`, "report-go.json",
			map[string]string{"package.json": `{}`, "report-go.json": `[{"Action":"pass","Package":"example","Test":"TestA"}]`},
			map[string]string{"package.json": `{}`, "report-go.json": `[{"Action":"fail","Package":"example","Test":"TestA"}]`},
		},
	} {
		t.Run(k.key, func(t *testing.T) {
			text, err := os.ReadFile(filepath.Join(policies, k.key+".rego"))
			if err != nil {
				t.Fatal(err)
			}
			rego, err := json.Marshal(string(text))
			if err != nil {
				t.Fatal(err)
			}
			files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", scoped: true}}}, "conftest", "config")
			files["rulebook/lang/go/rules/errors.jsonl"] = `{"id":"go.errors.1","statement":"Hold the key.","strength":"must","status":"active","origin":"authored",` +
				`"scopes":["s-1"],"tags":["go","go.errors","lang"],"sources":[{"ref":"effective-go","backs":"statement"}],` +
				`"pairs":[{"number":1,"target":"config"}],"bindings":[{"tool":"conftest","target":"config","entry":"` + k.key + `",` +
				`"options":{"rego":` + string(rego) + k.asks + `},"severity":"error","rung":1,"run_point":"push","pair":1,"pair_path":"` + k.at + `"}]}` + "\n"
			for side, folder := range map[string]map[string]string{"good": k.good, "bad": k.bad} {
				for name, body := range folder {
					files["rulebook/pairs/go.errors.1/1/"+side+"/"+name] = body + "\n"
				}
			}
			env := trialEnv(t)
			dir := owned(t)
			for name, body := range files {
				write(t, filepath.Join(dir, filepath.FromSlash(name)), body)
			}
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
			cells := 0
			for _, c := range grid.Cells {
				if c.Tool != "conftest" || !strings.HasPrefix(c.Binding, "go.errors.1#") {
					continue
				}
				cells++
				if c.Result != "pass" {
					t.Errorf("%s: %s %s", c.Binding, c.Result, c.Reason)
				}
			}
			if cells == 0 {
				t.Error("the rule has no cell")
			}
		})
	}
}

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
