// A trial, never merged: it runs the tree's own bundles with gragas at the pin
// of gate/pins.conf, in made-up projects and a made-up rulebook.
package configs_test

import (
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

// TestTrialInitOfAPartNotFollowed: a release whose one Conftest rule belongs to the part go. A project that follows
// the part ts alone has its files placed, with no policy and no script of Conftest. A project that follows go is the
// control: the same release places the policy there.
func TestTrialInitOfAPartNotFollowed(t *testing.T) {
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
	files := tables(project{glob: "**/*.json", bound: []binding{{key: "one", scoped: true, options: options}}}, "conftest", "config")
	// A second part, ts, with one draft rule that no tool holds.
	also := func(name, old, new string) {
		if !strings.Contains(files[name], old) {
			t.Fatalf("%s holds no %q: %s", name, old, files[name])
		}
		files[name] = strings.Replace(files[name], old, new, 1)
	}
	also("rulebook/rulebook.json", `"parts": [`, `"parts": [{"key": "ts", "name": "TypeScript", "concerns": [{"key": "errors", "name": "Errors"}]}, `)
	files["rulebook/tags.jsonl"] += `{"description":"TypeScript","dimension_id":"part","position":2,"tag_id":"ts"}` + "\n" +
		`{"description":"Errors of TypeScript","dimension_id":"concern","position":2,"tag_id":"ts.errors"}` + "\n"
	files["rulebook/tag_relations.jsonl"] += `{"related_tag_id":"lang","relation":"implies","tag_id":"ts"}` + "\n" +
		`{"related_tag_id":"ts","relation":"implies","tag_id":"ts.errors"}` + "\n"
	files["rulebook/lang/ts/rules/errors.jsonl"] = `{"id":"ts.errors.1","statement":"Hold the key.","tags":["ts","ts.errors","lang"]}` + "\n"

	bin := gragas(t)
	settings := "GRAGAS_CONFIG=" + toolSettings(t, "conftest@0.71.1", program, sandboxOf(read))
	env := append(trialEnv(t), settings, "COLUMNS=10000")
	named := func(env []string, dir string) {
		run(t, dir, env, "git", "init", "--quiet")
		run(t, dir, env, "git", "config", "user.name", "Example Person")
		run(t, dir, env, "git", "config", "user.email", "person@example.invalid")
	}
	commit := func(env []string, dir, message string) {
		run(t, dir, env, "git", "add", "-A")
		run(t, dir, env, "git", "commit", "--quiet", "-m", message)
	}

	top := owned(t)
	book, out, checkers := filepath.Join(top, "book"), filepath.Join(top, "releases"), filepath.Join(top, "checkers")
	for path, text := range files {
		write(t, filepath.Join(book, filepath.FromSlash(path)), text)
	}
	for _, path := range []string{out, checkers} {
		if err := os.MkdirAll(path, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	named(env, book)
	if err := approve(book, book, env, bin, from, "conftest@"+version); err != nil {
		t.Fatal(err)
	}
	run(t, book, env, bin, "preset", "--apply")
	commit(env, book, "the small book")
	run(t, book, env, bin, "release", "--releases", out, "--checkers", checkers, "--apply")
	made, err := os.ReadDir(out)
	if err != nil || len(made) != 1 {
		t.Fatalf("%s holds %d releases, want one: %v", out, len(made), err)
	}
	bare := filepath.Join(top, "book.git")
	run(t, book, env, bin, "release", "tag", filepath.Join(out, made[0].Name()), "--apply")
	run(t, book, env, "git", "clone", "--quiet", "--bare", book, bare)
	rel := release{from: filepath.ToSlash(bare), version: made[0].Name()}

	for name, part := range map[string]string{"follows the part": "part:go", "does not follow it": "part:ts"} {
		t.Run(name, func(t *testing.T) {
			// A home of its own: an approval of another project would leave no line to approve by.
			env := append(trialEnv(t), settings, "COLUMNS=10000")
			dir := owned(t)
			write(t, filepath.Join(dir, "config.json"), "{}\n")
			named(env, dir)
			commit(env, dir, "the project")
			words := []string{"init", "--kind", "project", "--rulebook", "example", "--from", rel.from,
				"--version", rel.version, "--tags", part}
			_, hash := approveRelease(t, dir, env, bin, rel, words)
			said, code := try(dir, env, bin, append(words, "--content-hash", hash, "--apply")...)
			t.Logf("TRIAL %s: init ended %d\n%s", part, code, said)
			if code != 0 || strings.Contains(strings.Join(strings.Fields(said), " "), "could not be built") {
				t.Fatalf("init ended %d", code)
			}
			placed, err := filepath.Glob(filepath.Join(dir, ".gragas", "presets", "conftest", "*"))
			if err != nil {
				t.Fatal(err)
			}
			policies, scripts := 0, 0
			for _, path := range placed {
				t.Logf("TRIAL %s: placed %s", part, filepath.Base(path))
				switch {
				case strings.HasSuffix(path, ".rego"):
					policies++
				case filepath.Base(path) == "run.sh":
					scripts++
				}
			}
			want := 0
			if part == "part:go" {
				want = 1
			}
			if policies != want || scripts != want {
				t.Errorf("%s: %d policies and %d scripts placed, want %d of each", part, policies, scripts, want)
			}
		})
	}
}
