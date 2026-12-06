package workflows

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// redBundleFile is the workflow that writes a new bundle's recording and cases onto its red/ branch.
const redBundleFile = ".github/workflows/red-bundle.yml"

// bundlePath is the one shape of path the workflow writes, and the two places that read it (the job that
// uploads and the job that commits) hold it in this form.
const bundlePath = `^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/testdata/(cases|recordings)/[A-Za-z0-9._/+-]+$`

type redBundleStep struct {
	Name string         `yaml:"name"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
	Env  map[string]any `yaml:"env"`
	Run  string         `yaml:"run"`
}

type redBundleWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Needs       any               `yaml:"needs"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []redBundleStep   `yaml:"steps"`
	} `yaml:"jobs"`
}

// redBundleCodeRuns is a program of the branch, or a runtime that would run one: the commit job runs none.
var redBundleCodeRuns = regexp.MustCompile(`(?m)(?:^|[\s;&|(` + "`" + `])(go|sh|bash|node|npm|pnpm|task|make|python3?|\./[^\s]+)(?:\s|$)`)

// TestTheRedBundleWorkflowWritesOnlyANewBundlesAnswers: red-bundle.yml runs on a push to a red/ branch
// alone, in two jobs. The write job reads the repository (contents: read, a checkout that keeps no
// credential, no push, no gh), runs the branch's own code, and uploads a path only under a bundle's
// testdata/cases or testdata/recordings, refusing any other, a symlink and a path outside the checkout,
// copying with --no-dereference. The commit job alone writes: it runs no program of the branch, takes the
// artifact as its only input, refuses a path of another shape and a bundle RELEASES records, writes to a
// ref under red/ only and pushes to that branch alone. It is the one workflow besides golden-update.yml
// that names -update, and no gate runs it. Risk: the branch's code with a write token, an answer written
// onto main or a tag, a released bundle changed, a file of the runner copied through a link. Planted
// failures: each is judged unsound.
func TestTheRedBundleWorkflowWritesOnlyANewBundlesAnswers(t *testing.T) {
	t.Parallel()
	text := read(t, redBundleFile)
	for _, p := range redBundleProblems(text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"it runs on main", "    branches: ['red/**']\n", "    branches: ['red/**', main]\n"},
		{"it runs by a pull request", "on:\n  push:\n", "on:\n  pull_request:\n  push:\n"},
		{"the workflow's token writes", "\npermissions:\n  contents: read\n\njobs:", "\npermissions:\n  contents: write\n\njobs:"},
		{"the write job's token writes", "    permissions:\n      contents: read\n    defaults:", "    permissions:\n      contents: write\n    defaults:"},
		{"the commit job's token reads", "    permissions:\n      contents: write\n", "    permissions:\n      contents: read\n"},
		{"the commit job gains a permission", "    permissions:\n      contents: write\n", "    permissions:\n      contents: write\n      pull-requests: write\n"},
		{"the write job's checkout keeps its credential", "          fetch-depth: 0\n          persist-credentials: false\n", "          fetch-depth: 0\n          persist-credentials: true\n"},
		{"the write job pushes", "            go test -count=1 -run . \"./plugins/$name\" -update\n", "            go test -count=1 -run . \"./plugins/$name\" -update\n            git push origin HEAD\n"},
		{"the write job runs gh", "            go test -count=1 -run . \"./plugins/$name\" -update\n", "            go test -count=1 -run . \"./plugins/$name\" -update\n            gh pr list\n"},
		{"the write job reads a secret", "          set -eu\n          go_pin=", "          set -eu\n          go_pin=\"${{ secrets.GITHUB_TOKEN }}\"\n          go_pin="},
		{"the commit job runs go", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n          go run ./gate\n"},
		{"the commit job runs a script of the branch", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n          sh gate/export.sh\n"},
		{"the commit job pastes an expression", "          set -eu\n          refuse()", "          set -eu\n          echo ${{ github.event.head_commit.message }}\n          refuse()"},
		{"the commit job takes another ref", "            refs/heads/red/?*) ;;\n", "            refs/heads/?*) ;;\n"},
		{"the commit job pushes to another ref", `"$REPO_URL" "HEAD:refs/heads/$BRANCH"`, `"$REPO_URL" "HEAD:refs/heads/main"`},
		{"the commit job forces the push", `push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL"`, `push --force "$REPO_URL"`},
		{"the commit job pushes with no lease", `push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL"`, `push "$REPO_URL"`},
		{"the commit job leases another commit", `--force-with-lease="refs/heads/$BRANCH:$SHA"`, `--force-with-lease="refs/heads/$BRANCH"`},
		{"the commit job does not hold the commit the answers were written at", `[ "$(cat "$in/written-at-commit.txt")" = "$SHA" ] || refuse`, `true || refuse`},
		{"the commit job does not refuse a released bundle", `refuse "$rel is inside $name/v$v, a released bundle, which is never edited"`, `true`},
		{"the commit job copies through a link", "cp --no-dereference --preserve=mode,timestamps -- \"$f\" \"$rel\"", "cp -p \"$f\" \"$rel\""},
		{"the commit job does not refuse a path of another shape", "refuse \"$rel is not under a bundle's testdata/cases or testdata/recordings\"", "true"},
		{"the write job does not refuse a path of another shape", "is not under a bundle's testdata/cases or testdata/recordings: it is not copied\"\n              refused=1", "is not under a bundle's testdata/cases or testdata/recordings: it is not copied\"\n              refused=0"},
		{"the write job copies through a link", "cp --no-dereference --preserve=mode,timestamps -- \"$f\" \"$out/files/$f\"", "cp -p \"$f\" \"$out/files/$f\""},
		{"the write job does not refuse a symlink", `if [ -L "$f" ]; then`, `if false; then`},
		{"the write job does not run the recipe of a new bundle alone", "            if [ -n \"$cases\" ] && [ -n \"$recs\" ]; then\n              continue\n            fi\n", ""},
		{"the write job does not leave a released bundle alone", "            if [ -f RELEASES ] && grep -v -E '^(#|$)' RELEASES | cut -d' ' -f1 | grep -q -x -F -- \"$name/v$v\"; then\n              continue\n            fi\n", ""},
		{"the commit job checks out a ref of its input", "          ref: ${{ github.sha }}\n          persist-credentials: false\n", "          ref: ${{ github.head_ref }}\n          persist-credentials: false\n"},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, redBundleFile, plant.old)
			continue
		}
		if len(redBundleProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// redBundleProblems is what is wrong with the text of red-bundle.yml.
func redBundleProblems(text string) []string {
	var w redBundleWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"push"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not on a push alone")
	}
	if push, ok := w.On["push"].(map[string]any); !ok || fmt.Sprint(push["branches"]) != "[red/**]" {
		out = append(out, fmt.Sprint("its push names ", w.On["push"], ", not the branches red/** alone"))
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, fmt.Sprint("the workflow's permissions are ", w.Permissions, ", not contents: read alone"))
	}
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"commit", "write"}) {
		return append(out, "its jobs are "+strings.Join(keys, ", ")+", not write and commit")
	}
	if fmt.Sprint(w.Jobs["commit"].Needs) != "write" {
		out = append(out, "the commit job does not need the write job")
	}
	// The write job: reads, and runs the branch's code with nothing to push with.
	wj := w.Jobs["write"]
	if len(wj.Permissions) != 1 || wj.Permissions["contents"] != "read" {
		out = append(out, fmt.Sprint("job write's permissions are ", wj.Permissions, ", not contents: read alone"))
	}
	for _, s := range wj.Steps {
		out = append(out, redBundleSecretProblems("write", s)...)
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
			out = append(out, "job write's checkout keeps its credential: persist-credentials is not false")
		}
		for _, m := range pushes.FindAllStringSubmatch(s.Run, -1) {
			out = append(out, "job write step "+s.Name+" runs "+m[1])
		}
	}
	// The commit job: the one writer, and no program of the branch.
	cj := w.Jobs["commit"]
	if len(cj.Permissions) != 1 || cj.Permissions["contents"] != "write" {
		out = append(out, fmt.Sprint("job commit's permissions are ", cj.Permissions, ", not contents: write alone"))
	}
	for _, s := range cj.Steps {
		out = append(out, redBundleSecretProblems("commit", s)...)
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			if s.With["persist-credentials"] != false {
				out = append(out, "job commit's checkout keeps its credential: persist-credentials is not false")
			}
			if s.With["ref"] != "${{ github.sha }}" {
				out = append(out, fmt.Sprint("job commit's checkout takes ", s.With["ref"], ", not the pushed commit's github.sha"))
			}
		}
		if strings.Contains(s.Run, "${{") {
			out = append(out, "job commit step "+s.Name+" pastes an expression into its script: an input reaches a step through its env alone")
		}
		for _, m := range redBundleCodeRuns.FindAllStringSubmatch(s.Run, -1) {
			out = append(out, "job commit step "+s.Name+" runs "+m[1]+": this job runs no program of the branch")
		}
	}
	// What the commit step holds: the ref, the commit, the shape of a path, a released bundle, no link, one push.
	commit := ""
	for _, s := range cj.Steps {
		if strings.Contains(s.Run, "git commit") {
			commit = s.Run
		}
	}
	for _, want := range []string{
		"refs/heads/red/?*) ;;",
		`[ "$REF" = "refs/heads/$BRANCH" ] || refuse`,
		`[ "$(cat "$in/written-at-commit.txt")" = "$SHA" ] || refuse`,
		`grep -q -x -F -- "$name/v$v"`,
		`a released bundle, which is never edited`,
		`refuse "$rel is not under a bundle's testdata/cases or testdata/recordings"`,
		`[ -f "$f" ] && [ ! -L "$f" ] || refuse`,
		"cp --no-dereference ",
		`push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL" "HEAD:refs/heads/$BRANCH"`,
		bundlePath,
	} {
		if !strings.Contains(commit, want) {
			out = append(out, fmt.Sprintf("job commit's step does not hold %q", want))
		}
	}
	if strings.Contains(commit, "--force ") || strings.Contains(commit, "push -f") || strings.Contains(commit, "--force=") {
		out = append(out, "job commit forces its push")
	}
	if n := strings.Count(commit, "git -c") + strings.Count(commit, " push "); n != 2 {
		out = append(out, "job commit does not push exactly once, to the branch")
	}
	// What the write job holds: the path shape, no link, the RELEASES and the new-bundle conditions.
	up := ""
	for _, s := range wj.Steps {
		up += s.Run + "\n"
	}
	for _, want := range []string{
		bundlePath,
		`if [ -L "$f" ]; then`,
		`if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`,
		"cp --no-dereference ",
		"is not under a bundle's testdata/cases or testdata/recordings: it is not copied\"\n    refused=1",
		"refused=1",
		`grep -q -x -F -- "$name/v$v"`,
		`if [ -n "$cases" ] && [ -n "$recs" ]; then`,
		"go test -count=1 -run . \"./plugins/$name\" -update",
	} {
		if !strings.Contains(up, want) {
			out = append(out, fmt.Sprintf("job write does not hold %q", want))
		}
	}
	return out
}

// redBundleSecretProblems is what is wrong with a step that takes a secret: none does, and a job's
// token reaches a step by github.token in its env alone, in the commit job.
func redBundleSecretProblems(job string, s redBundleStep) []string {
	var out []string
	for k, v := range s.Env {
		vs, _ := v.(string)
		if strings.Contains(vs, "secrets.") {
			out = append(out, "job "+job+" step "+s.Name+" reads a secret into "+k)
		}
		if job == "write" && strings.Contains(vs, "github.token") {
			out = append(out, "job write step "+s.Name+" reads the token into "+k)
		}
	}
	for _, v := range s.With {
		if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
			out = append(out, "job "+job+" step "+s.Name+" hands an action a secret")
		}
	}
	if strings.Contains(s.Run, "secrets.") {
		out = append(out, "job "+job+" step "+s.Name+" names a secret in its script")
	}
	return out
}

// redBundleFinds are the two lines of the write step that look for a bundle's cases and recordings.
var redBundleFinds = regexp.MustCompile(`(?m)^\s*(?:cases|recs)=\$\(find .*\)$`)

// TestTheRedBundleStepSurvivesABundleWithNoCasesOrRecordings: the write step runs under bash -e -o pipefail,
// and a new bundle has no testdata/cases and no testdata/recordings folder, so a find that names one exits 1.
// With no `|| true` in the substitution the step ended there with no message, before the recipe ran, on every
// new bundle. The test runs the two lines the step has, in that shell, on a bundle with neither folder, with
// only cases, and with only recordings; each must come out with the empty or the found name and no failure.
// Planted failure: the two lines as they were, with no `|| true`, fail on a bundle with neither folder.
func TestTheRedBundleStepSurvivesABundleWithNoCasesOrRecordings(t *testing.T) {
	t.Parallel()
	lines := redBundleFinds.FindAllString(read(t, redBundleFile), -1)
	if len(lines) != 2 {
		t.Fatalf("%s holds %d lines that look for cases or recordings, not 2", redBundleFile, len(lines))
	}
	// The guard is on those two lines and nowhere else: a third `|| true` would hide a failure the test does not run.
	if n := strings.Count(read(t, redBundleFile), "|| true"); n != 2 {
		t.Fatalf("%s holds %d `|| true`, not the 2 on the lines that look for cases and recordings", redBundleFile, n)
	}
	run := func(t *testing.T, finds []string, have ...string) (string, error) {
		t.Helper()
		top := t.TempDir()
		d := filepath.Join(top, "plugins", "fixture", "0.0.1") + "/"
		for _, f := range have {
			if err := os.MkdirAll(filepath.Join(d, filepath.Dir(f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(d, f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		// Quoted, and in the slash form, so a path with a space or a Windows path's backslashes reaches bash whole.
		script := "d='" + filepath.ToSlash(d) + "'\n" + strings.Join(finds, "\n") + "\nprintf 'cases=[%s] recs=[%s]' \"${cases:-}\" \"${recs:-}\"\n"
		out, err := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", script).CombinedOutput()
		return string(out), err
	}
	for _, c := range []struct {
		name string
		have []string
		want string
	}{
		{"neither folder", nil, "cases=[] recs=[]"},
		{"only cases", []string{"testdata/cases/1-plan/request.json"}, "recs=[]"},
		{"only recordings", []string{"testdata/recordings/1.0.0/run.json"}, "cases=[] recs=["},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := run(t, lines, c.have...)
			if err != nil {
				t.Fatalf("the step's lines failed on a bundle with %s: %v: %s", c.name, err, out)
			}
			if !strings.Contains(out, c.want) {
				t.Fatalf("on a bundle with %s the lines gave %q, which holds no %q", c.name, out, c.want)
			}
		})
	}
	t.Run("planted: the lines with no || true", func(t *testing.T) {
		var bare []string
		for _, l := range lines {
			bare = append(bare, strings.Replace(l, " || true)", ")", 1))
		}
		if slices.Equal(bare, lines) {
			t.Fatal("the lines hold no `|| true` to take out")
		}
		if out, err := run(t, bare); err == nil {
			t.Fatalf("the lines with no || true came through on a bundle with neither folder: %s", out)
		}
	})
}
