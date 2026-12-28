package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-gitrun/gitenv/gittest"
	"go.yaml.in/yaml/v3"
)

// planStub stands in for gate/release.sh in the throwaway repository: plan prints the line release-tags.sh
// reads, and is red for a folder with no plugin.json, as the real one is. It builds nothing.
const planStub = `#!/bin/sh
set -eu
folder="plugins/${2%%/*}/${2#*/v}"
[ "$1" != tagged ] || { echo "release: tagged: $2"; exit 0; }
[ "$1" = plan ] || exit 2
[ -f "$folder/plugin.json" ] || { echo "release: $folder holds no plugin.json" >&2; exit 1; }
echo "release: plan: $2 at $(git rev-parse HEAD): bundle: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
`

// emptyLedger is the RELEASES of a throwaway repository: no tag recorded.
const emptyLedger = "# the ledger\n"

// tagsRepo is a throwaway repository with a bare origin of its own, this tree's release-tags.sh, the stub
// plan, an empty ledger and a commit that holds files. Its git reads no setting of the caller's.
type tagsRepo struct {
	dir string
	env []string
}

func newTagsRepo(t *testing.T, files ...string) tagsRepo {
	t.Helper()
	contents := map[string]string{releaseScript: read(t, releaseScript), "gate/release-verify.sh": read(t, "gate/release-verify.sh"), "gate/release.sh": planStub, releaseRecords: emptyLedger}
	for _, f := range files {
		contents[f] = "{}\n"
	}
	_, clone := gittest.Pair(t)
	gittest.Write(t, clone, contents)
	gittest.Commit(t, clone, "a tree")
	// No identity is given: release-tags.sh sets the one its tags are made under.
	env := slices.DeleteFunc(gittest.Git(t.TempDir()), func(kv string) bool {
		return strings.HasPrefix(kv, "GIT_AUTHOR_") || strings.HasPrefix(kv, "GIT_COMMITTER_")
	})
	return tagsRepo{dir: clone, env: env}
}

// releaseTags runs release-tags.sh for the plugin and returns what it said, the tags the repository then
// holds and the tags its ledger names.
func (r tagsRepo) releaseTags(t *testing.T, plugin string) (said string, tags, ledger []string, err error) {
	t.Helper()
	cmd := exec.Command("sh", releaseScript, plugin)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	b, readErr := os.ReadFile(filepath.Join(r.dir, releaseRecords))
	if readErr != nil {
		t.Fatal(readErr)
	}
	for line := range strings.Lines(string(b)) {
		if tag, _, ok := strings.Cut(line, " "); ok && tag != "#" {
			ledger = append(ledger, tag)
		}
	}
	list := exec.Command(gittest.GitPath(t), "tag", "--list")
	list.Dir, list.Env = r.dir, r.env
	held, listErr := list.Output()
	if listErr != nil {
		t.Fatal(listErr)
	}
	return string(out), strings.Fields(string(held)), ledger, err
}

// TestTheReleaseTagsOnlyVersionFolders: a plugin's folder that is no version (no plugin.json, and a name
// that begins with no digit, as eslint's _pnpm) is passed by, so the release tags and records the version
// beside it alone; a version folder that lacks its plugin.json is not passed by: the run is red, no tag is
// made and no line is recorded.
func TestTheReleaseTagsOnlyVersionFolders(t *testing.T) {
	t.Parallel()
	for _, plugin := range []string{"fixture"} {
		r := newTagsRepo(t, "plugins/fixture/1.0.0/plugin.json", "plugins/fixture/_tests/fixture.json")
		said, tags, ledger, err := r.releaseTags(t, plugin)
		want := []string{"fixture/v1.0.0"}
		if err != nil || !slices.Equal(tags, want) || !slices.Equal(ledger, want) {
			t.Errorf("a folder that is no version, plugin %q: %v, tags %q, ledger %q, want %q in both\n%s", plugin, err, tags, ledger, want, said)
		}
	}

	r := newTagsRepo(t, "plugins/fixture/1.0.0/plugin.json", "plugins/fixture/1.1.0/testdata/case.json")
	said, tags, ledger, err := r.releaseTags(t, "fixture")
	if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, "the plan of fixture/v1.1.0 is red") {
		t.Errorf("a version folder with no plugin.json: %v, tags %q, ledger %q, want a red plan and neither\n%s", err, tags, ledger, said)
	}
}

// listTemplate is how the release tasks name the value of PLUGIN.
const listTemplate = `{{default "" .PLUGIN}}`

// asTask runs the Taskfile's task in the repository as task fills it: the value written in place of its
// template, in the command's text and in the task's variables of the environment.
func (r tagsRepo) asTask(t *testing.T, name, plugin string) (string, error) {
	t.Helper()
	var f struct {
		Tasks map[string]map[string]any `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(read(t, "Taskfile.yml")), &f); err != nil {
		t.Fatal(err)
	}
	cmds, _ := f.Tasks[name]["cmds"].([]any)
	if len(cmds) != 1 {
		t.Fatalf("the %s task is not one command", name)
	}
	step, _ := cmds[0].(map[string]any)
	text, _ := step["cmd"].(string)
	cmd := exec.Command("sh", "-c", strings.ReplaceAll(text, listTemplate, plugin))
	cmd.Dir, cmd.Env = r.dir, slices.Clone(r.env)
	env, _ := f.Tasks[name]["env"].(map[string]any)
	for key, value := range env {
		s, _ := value.(string)
		cmd.Env = append(cmd.Env, key+"="+strings.ReplaceAll(s, listTemplate, plugin))
	}
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// TestAQuoteMarkInAReleaseNameRunsNothing: a name that ends a quoting and goes on as a command reaches the
// script as one name, which refuses it, so nothing it says is run. Risk: a task that writes the name into its
// command's text.
func TestAQuoteMarkInAReleaseNameRunsNothing(t *testing.T) {
	t.Parallel()
	for task, refusal := range map[string]string{releaseTask: "release-tags: ", "release-verify": "release-verify: "} {
		r := newTagsRepo(t, "plugins/b/2.0.0/plugin.json")
		said, err := r.asTask(t, task, "b'; : > ran; : '")
		if _, statErr := os.Stat(filepath.Join(r.dir, "ran")); err == nil || statErr == nil || !strings.HasPrefix(said, refusal) {
			t.Errorf("%s with a quote mark: %v, the planted command ran %t, want a refusal and no run\n%s", task, err, statErr == nil, said)
		}
	}
}

// TestTheReleaseTakesAList: the plugins named, a comma between them, are tagged and recorded together and
// rebuilt together, and no other; a bad name in the middle, a name twice, an empty name and one red plan among
// green ones leave no tag and no line.
func TestTheReleaseTakesAList(t *testing.T) {
	t.Parallel()
	files := []string{"plugins/a-1/1.0.0/plugin.json", "plugins/b/2.0.0/plugin.json", "plugins/other/1.0.0/plugin.json"}
	r := newTagsRepo(t, files...)
	gittest.Push(t, r.dir, "origin", "HEAD:refs/heads/main")
	said, tags, ledger, err := r.releaseTags(t, "b,a-1")
	want := []string{"a-1/v1.0.0", "b/v2.0.0"}
	if err != nil || !slices.Equal(tags, want) || !slices.Equal(ledger, want) {
		t.Fatalf("a list of two: %v, tags %q, ledger %q, want %q in both\n%s", err, tags, ledger, want, said)
	}
	gittest.Write(t, r.dir, map[string]string{releaseRecords: emptyLedger})
	cmd := exec.Command("sh", "gate/release-verify.sh", "b,a-1")
	cmd.Dir, cmd.Env = r.dir, r.env
	if out, err := cmd.CombinedOutput(); err != nil || !strings.Contains(string(out), "2 tags rebuilt") {
		t.Errorf("the rebuild of a list of two: %v\n%s", err, out)
	}

	for _, plugins := range []string{"a-1,-x,b", "a-1,none,b", "a-1,b,a-1", "a-1,,b", ",a-1", "a-1,", "a-1 b"} {
		r := newTagsRepo(t, files...)
		said, tags, ledger, err := r.releaseTags(t, plugins)
		if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.HasPrefix(said, "release-tags: ") {
			t.Errorf("plugins %q: %v, tags %q, ledger %q, want a refusal and neither\n%s", plugins, err, tags, ledger, said)
		}
	}

	r = newTagsRepo(t, "plugins/a-1/1.0.0/plugin.json", "plugins/b/2.0.0/testdata/case.json", "plugins/other/1.0.0/plugin.json")
	said, tags, ledger, err = r.releaseTags(t, "a-1,b,other")
	if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, "the plan of b/v2.0.0 is red") {
		t.Errorf("one red plan among green ones: %v, tags %q, ledger %q, want neither\n%s", err, tags, ledger, said)
	}
}
