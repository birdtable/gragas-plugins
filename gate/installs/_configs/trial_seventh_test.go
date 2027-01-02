// A trial, never merged: it runs the tree's own bundles with gragas at the pin
// of gate/pins.conf, in made-up projects and a made-up rulebook.
package configs_test

import (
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

// TestTrialPresetOfARuleThatIsOff: gragas with the tree's Conftest module over a book whose one Conftest rule is off
// builds green and places no policy. The same book with the rule on is the control: it places one.
func TestTrialPresetOfARuleThatIsOff(t *testing.T) {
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
	const options = `{"rego":"package gragas.one\n\nimport rego.v1\n\ndeny contains \"one\" if input[_].contents.one\n"}`
	for name, severity := range map[string]string{
		"on":  `"severity":"error"`,
		"off": `"severity":"off","reason":"the project does not want it"`,
	} {
		t.Run(name, func(t *testing.T) {
			env := trialEnv(t)
			dir := owned(t)
			files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", options: options}}}, "conftest", "config")
			rules := "rulebook/lang/go/rules/errors.jsonl"
			if !strings.Contains(files[rules], `"severity":"error"`) {
				t.Fatalf("the book has no severity to set: %s", files[rules])
			}
			files[rules] = strings.Replace(files[rules], `"severity":"error"`, severity, 1)
			files["config.json"] = "{}\n"
			for path, text := range files {
				write(t, filepath.Join(dir, filepath.FromSlash(path)), text)
			}
			bin := gragas(t)
			env = append(env, "GRAGAS_CONFIG="+toolSettings(t, "conftest@0.71.1", program, sandboxOf(read)), "COLUMNS=10000")
			run(t, dir, env, "git", "init", "--quiet")
			run(t, dir, env, "git", "config", "user.name", "Example Person")
			run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
			if err := approve(dir, dir, env, bin, from, "conftest@"+version); err != nil {
				t.Fatal(err)
			}
			said, code := try(dir, env, bin, "preset", "--apply")
			t.Logf("TRIAL %s: preset ended %d\n%s", name, code, said)
			if code != 0 {
				t.Fatalf("preset ended %d", code)
			}
			placed, err := filepath.Glob(filepath.Join(dir, ".gragas", "presets", "conftest", "*"))
			if err != nil {
				t.Fatal(err)
			}
			policies := 0
			for _, path := range placed {
				t.Logf("TRIAL %s: placed %s", name, filepath.Base(path))
				if strings.HasSuffix(path, ".rego") {
					policies++
				}
			}
			if (name == "on") != (policies > 0) {
				t.Errorf("%s: %d policies placed", name, policies)
			}
		})
	}
}
