// Package workflows holds the repository's workflows to the rules a test can read from their text.
package workflows

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// pushes is a command that pushes or reaches the remote, as a word of a script: at a line's start or after
// a space, a shell operator, a backtick or a path's /, so a message such as "through a link" is not gh.
var pushes = regexp.MustCompile(`(?m)(?:^|[\s;&|(/` + "`" + `])(git\s+(?:push|remote|config)|gh)(?:[\s;&|)` + "`" + `]|$)`)

// root is the repository's top folder, two above this module's.
var root = filepath.Join("..", "..")

// goldenUpdateFile is the one workflow that passes -update: a person dispatches it, and it writes
// the case answers of one plugin's tests and uploads them for that person to read and commit.
const goldenUpdateFile = ".github/workflows/golden-update.yml"

type goldenUpdateStep struct {
	Name string         `yaml:"name"`
	ID   string         `yaml:"id"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
	Env  map[string]any `yaml:"env"`
	Run  string         `yaml:"run"`
}

// The branch input's refusals and the step that resolves it: the input is a plain branch name, its head
// is read from this repository alone as exactly one commit, and the checkout takes that commit.
const (
	goldenUpdateRefuseRefs  = `refs/*) refuse "branch starts with refs/: give a branch's own name" ;;`
	goldenUpdateRefuseHex   = `if [[ "$BRANCH" =~ ^[0-9a-fA-F]{7,40}$ ]]; then refuse`
	goldenUpdateRefuseOdd   = `*[!A-Za-z0-9._/-]* | /* | */) refuse`
	goldenUpdateLsRemote    = `git ls-remote "$REPO_URL" "refs/heads/$BRANCH"`
	goldenUpdateOneHead     = `[ "$lines" -eq 1 ] || refuse`
	goldenUpdateThisRepoURL = "${{ github.server_url }}/${{ github.repository }}.git"
)

type goldenUpdateWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string  `yaml:"permissions"`
		Steps       []goldenUpdateStep `yaml:"steps"`
	} `yaml:"jobs"`
}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestTheGoldenUpdateWorkflowPushesNothing: golden-update.yml runs by dispatch alone, reads the
// repository and writes nothing to it, its checkout keeps no credential and no step pushes, so a
// push from it fails; it passes -update to go test, and no other workflow passes it, since no gate
// does. No input is pasted into a script, and the copy into the artifact, which anyone signed in
// can read, refuses a symlink and a path outside the checkout and follows no link. The branch input
// is a plain branch name: one under refs/, one of 7 to 40 hex characters and one with another
// character are refused; its head is resolved on this repository alone as exactly one commit, and
// the checkout takes that commit; a dispatch naming refs/pull/N/head, a tag or a sha would run a
// fork's code in this repository's scope. Risk: a
// workflow that rewrites the case answers and commits them, so a gate passes the answers it just
// wrote, or that uploads a file of the runner through a link. Planted failures: each is judged
// unsound.
func TestTheGoldenUpdateWorkflowPushesNothing(t *testing.T) {
	t.Parallel()
	text := read(t, goldenUpdateFile)
	for _, p := range goldenUpdateProblems(text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"the job's token writes contents", "    permissions:\n      contents: read\n", "    permissions:\n      contents: write\n"},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"the token gains another permission", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: read\n  pull-requests: write\n"},
		{"the checkout keeps its credential", "          persist-credentials: false\n", "          persist-credentials: true\n"},
		{"a step pushes", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n          git push origin HEAD\n"},
		{"a step runs gh", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n          gh pr list\n"},
		{"a step runs gh in backticks", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n" + "          n=`gh pr list`\n"},
		{"a step runs gh by its path", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n", `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n" + "          /usr/bin/gh pr list\n"},
		{"a step reads a secret", "          PLUGIN: ${{ inputs.plugin }}\n          PATTERN: ${{ inputs.pattern }}\n        run: |\n          if", "          PLUGIN: ${{ inputs.plugin }}\n          TOKEN: ${{ secrets.GITHUB_TOKEN }}\n          PATTERN: ${{ inputs.pattern }}\n        run: |\n          if"},
		{"a push runs it", "on:\n  workflow_dispatch:\n", "on:\n  push:\n  workflow_dispatch:\n"},
		{"go test runs without -update", `"./plugins/$PLUGIN" -update`, `"./plugins/$PLUGIN"`},
		{"an input is pasted into a script", `-run "$PATTERN" "./plugins/$PLUGIN" -update`, `-run "${{ inputs.pattern }}" "./plugins/$PLUGIN" -update`},
		{"the copy follows a link", "cp --no-dereference --preserve=mode,timestamps", "cp -p"},
		{"a symlink is not refused", `if [ -L "$f" ]; then`, `if false; then`},
		{"a path outside the checkout is not refused", `if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`, `if false; then`},
		{"a branch under refs/ is not refused", goldenUpdateRefuseRefs, `refs/*) ;;`},
		{"a commit's hex name is not refused", goldenUpdateRefuseHex, `if false; then refuse`},
		{"a branch with another character is not refused", goldenUpdateRefuseOdd, `*[!A-Za-z0-9._/~^:-]* | /* | */) refuse`},
		{"the checkout takes the input's text", "ref: ${{ steps.head.outputs.sha }}", "ref: ${{ inputs.branch }}"},
		{"the head is not required to be one commit", goldenUpdateOneHead, `true || refuse`},
		{"the head is read from another repository", goldenUpdateThisRepoURL, "https://github.com/someone/fork.git"},
		{"a released bundle's change is not named", `if grep -q -F -x -- "$bundle" <(cut -d' ' -f1 RELEASES 2>/dev/null); then`, `if false; then`},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, goldenUpdateFile, plant.old)
			continue
		}
		if len(goldenUpdateProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
	// A word that only holds gh or git push is no command: each of these is judged sound.
	for _, sound := range []string{"echo \"$f is reached through a link\"", "echo \"a sigh, then a git pushover\""} {
		step := `          go test -count=1 -run "$PATTERN" "./plugins/$PLUGIN" -update` + "\n"
		planted := strings.Replace(text, step, step+"          "+sound+"\n", 1)
		if planted == text {
			t.Fatalf("%s holds no go test step to add %q to", goldenUpdateFile, sound)
		}
		if p := goldenUpdateProblems(planted); len(p) != 0 {
			t.Errorf("the message %q is judged a command: %v", sound, p)
		}
	}
	entries, err := os.ReadDir(filepath.Join(root, ".github", "workflows"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		name := ".github/workflows/" + e.Name()
		if name != goldenUpdateFile && strings.Contains(read(t, name), "-update") {
			t.Errorf("%s names -update: only %s, which no gate runs, may", name, goldenUpdateFile)
		}
	}
}

// goldenUpdateProblems is what is wrong with the text of golden-update.yml.
func goldenUpdateProblems(text string) []string {
	var w goldenUpdateWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	readOnly := func(where string, p map[string]string) {
		if len(p) != 1 || p["contents"] != "read" {
			out = append(out, where+"'s permissions are "+fmt.Sprint(p)+", not contents: read alone")
		}
	}
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"workflow_dispatch"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not by dispatch alone")
	}
	readOnly("the workflow", w.Permissions)
	if len(w.Jobs) == 0 {
		out = append(out, "it has no job")
	}
	out = append(out, goldenUpdateBranchProblems(w)...)
	update := 0
	for name, job := range w.Jobs {
		readOnly("job "+name, job.Permissions)
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
				out = append(out, "job "+name+"'s checkout keeps its credential: persist-credentials is not false")
			}
			for _, m := range pushes.FindAllStringSubmatch(s.Run, -1) {
				out = append(out, "step "+s.Name+" runs "+m[1])
			}
			for k, v := range s.Env {
				if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
					out = append(out, "step "+s.Name+" reads a secret into "+k)
				}
			}
			for _, v := range s.With {
				if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
					out = append(out, "step "+s.Name+" hands an action a secret")
				}
			}
			if strings.Contains(s.Run, "${{") {
				out = append(out, "step "+s.Name+" pastes an expression into its script: an input reaches a step through its env alone")
			}
			if strings.Contains(s.Run, "cp ") && (!strings.Contains(s.Run, "cp --no-dereference ") || !strings.Contains(s.Run, `[ -L "$f" ]`) || !strings.Contains(s.Run, `if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`)) {
				out = append(out, "step "+s.Name+" copies an answer without refusing a symlink and a path outside the checkout and without --no-dereference: the artifact is public")
			}
			if strings.Contains(s.Run, "cp ") && !strings.Contains(s.Run, `if grep -q -F -x -- "$bundle" <(cut -d' ' -f1 RELEASES 2>/dev/null); then`) {
				out = append(out, "step "+s.Name+" does not name a change inside a bundle RELEASES records, which is never edited")
			}
			if strings.Contains(s.Run, "go test") && strings.Contains(s.Run, "-update") {
				update++
			}
		}
	}
	if update != 1 {
		out = append(out, "no one step runs go test with -update")
	}
	return out
}

// goldenUpdateBranchProblems is what is wrong with how golden-update.yml takes its branch input: a step
// refuses a name that is not a plain branch's, a step resolves the branch's one head on this
// repository, and each checkout takes that head.
func goldenUpdateBranchProblems(w goldenUpdateWorkflow) []string {
	var out []string
	refused := false
	for name, job := range w.Jobs {
		resolved := ""
		for _, s := range job.Steps {
			if strings.Contains(s.Run, "git check-ref-format --branch") && strings.Contains(s.Run, goldenUpdateRefuseRefs) &&
				strings.Contains(s.Run, goldenUpdateRefuseHex) && strings.Contains(s.Run, goldenUpdateRefuseOdd) {
				refused = true
			}
			if strings.Contains(s.Run, goldenUpdateLsRemote) && strings.Contains(s.Run, goldenUpdateOneHead) &&
				s.Env["REPO_URL"] == goldenUpdateThisRepoURL && s.ID != "" {
				resolved = s.ID
			}
		}
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/checkout@") && (resolved == "" || s.With["ref"] != "${{ steps."+resolved+".outputs.sha }}") {
				out = append(out, "job "+name+"'s checkout takes "+fmt.Sprint(s.With["ref"])+", not the commit a step resolved as the branch's one head on this repository")
			}
		}
	}
	if !refused {
		out = append(out, "no step refuses a branch under refs/, one of 7 to 40 hex characters and one with a character a plain branch name does not hold")
	}
	return out
}

// testWorkflowFile is the workflow that runs the tests: on a pull request, on main and a tag, and on a
// push to a red/** branch, whose planted breaks prove a pull request's guards.
const testWorkflowFile = ".github/workflows/test.yml"

type redRunWorkflow struct {
	On struct {
		Push struct {
			Branches []string `yaml:"branches"`
		} `yaml:"push"`
	} `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Permissions map[string]string `yaml:"permissions"`
		Steps       []struct {
			Name string         `yaml:"name"`
			Uses string         `yaml:"uses"`
			With map[string]any `yaml:"with"`
		} `yaml:"steps"`
	} `yaml:"jobs"`
}

// TestARedBranchRunsTheTestsAndKeepsNothing: a push to red/** runs test.yml, so a red branch's run is
// the red line of the guards it breaks; the push branches are main and red/** alone. The run can keep
// nothing past itself: the workflow's token reads contents and no job's token writes, the file names
// no secret, and no step saves a cache (no actions/cache, and setup-go's cache is off). With no write
// and no secret, a red run records nothing and pushes nothing, and red/** is not main. Risk: a red
// branch whose run never starts, so a guard is called proved on no run, or a run of planted breaks
// that writes the repository, reads a secret or leaves a cache that a run on main restores.
// Planted failures: each is judged unsound.
func TestARedBranchRunsTheTestsAndKeepsNothing(t *testing.T) {
	t.Parallel()
	text := read(t, testWorkflowFile)
	for _, p := range redRunProblems(text) {
		t.Error(p)
	}
	const outcome = "          TEST_OUTCOME: ${{ steps.test.outcome }}\n"
	const runsOn = "    runs-on: ${{ matrix.os }}\n"
	for _, plant := range []struct{ name, old, new string }{
		{"a push to red/** runs nothing", "branches: [main, 'red/**']", "branches: [main]"},
		{"a push to any branch runs it", "branches: [main, 'red/**']", "branches: [main, '**']"},
		{"the workflow's token writes contents", "\npermissions:\n  contents: read\n", "\npermissions:\n  contents: write\n"},
		{"a job's token writes", runsOn, "    permissions:\n      contents: write\n" + runsOn},
		{"a step reads a secret", outcome, outcome + "          TOKEN: ${{ secrets.RELEASE_TOKEN }}\n"},
		{"setup-go saves its cache", "          cache: false\n", "          cache: true\n"},
		{"a step saves a cache", "      - name: go vet\n", "      - uses: actions/cache/save@v4\n        with:\n          path: .tools\n          key: tools\n      - name: go vet\n"},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, testWorkflowFile, plant.old)
			continue
		}
		if len(redRunProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// redRunProblems is what is wrong with the text of test.yml for a run of a red/** branch.
func redRunProblems(text string) []string {
	var w redRunWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	if b := slices.Sorted(slices.Values(w.On.Push.Branches)); !slices.Equal(b, []string{"main", "red/**"}) {
		out = append(out, "a push runs it on "+fmt.Sprint(b)+", not on main and red/** alone")
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, "the workflow's permissions are "+fmt.Sprint(w.Permissions)+", not contents: read alone")
	}
	if strings.Contains(text, "secrets.") {
		out = append(out, "it names a secret")
	}
	for name, job := range w.Jobs {
		for scope, level := range job.Permissions {
			if level != "read" && level != "none" {
				out = append(out, "job "+name+"'s token may "+level+" "+scope)
			}
		}
		for _, s := range job.Steps {
			if strings.HasPrefix(s.Uses, "actions/cache") {
				out = append(out, "job "+name+" uses "+s.Uses+": a red run saves a cache")
			}
			if strings.HasPrefix(s.Uses, "actions/setup-") && s.With["cache"] != false {
				out = append(out, "job "+name+"'s "+s.Uses+" saves its cache: cache is not false")
			}
		}
	}
	return out
}
