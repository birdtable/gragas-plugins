package workflows

import (
	"encoding/hex"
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
digest="$(printf '%s' "$2" | od -An -v -tx1 | tr -cd '0-9a-f')$(printf '%064d' 0)"
echo "release: plan: $2 at $(git rev-parse HEAD): bundle: sha256:$(printf '%.64s' "$digest")"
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
	contents := map[string]string{releaseScript: read(t, releaseScript), "gate/release-verify.sh": read(t, "gate/release-verify.sh"), "gate/release.sh": planStub, releasePlanScript: read(t, releasePlanScript), releaseRecords: emptyLedger}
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

// stubDigest is the digest planStub plans for the tag's bundle, a different one for each tag: the tag's
// bytes in hex, filled with zeros to 64.
func stubDigest(tag string) string {
	return (hex.EncodeToString([]byte(tag)) + strings.Repeat("0", 64))[:64]
}

// expected is the list of digests a release of the tags expects, as the stub plans them.
func expected(tags ...string) string {
	out := make([]string, len(tags))
	for i, tag := range tags {
		out[i] = tag + "@" + stubDigest(tag)
	}
	return strings.Join(out, ",")
}

// sh runs sh with the arguments in the folder, under the environment, and returns everything it said.
func (r tagsRepo) sh(t *testing.T, dir string, env []string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.Command("sh", args...)
	cmd.Dir, cmd.Env = dir, env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// git runs git in the folder with the repository's environment and returns what it printed.
func (r tagsRepo) git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command(gittest.GitPath(t), args...)
	cmd.Dir, cmd.Env = dir, r.env
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git %q: %v", args, err)
	}
	return strings.TrimSpace(string(out))
}

// releaseTags runs release-tags.sh for the plugin, expecting the digests named, and returns what it said, the
// tags the repository then holds and the tags its ledger names.
func (r tagsRepo) releaseTags(t *testing.T, plugin, expect string) (said string, tags, ledger []string, err error) {
	t.Helper()
	// The list goes by the environment, as the task hands it: on Windows an argument whose only blank is a
	// newline is not quoted, and sh reads it as two.
	env := append(slices.Clone(r.env), "EXPECT="+expect)
	said, err = r.sh(t, r.dir, env, "-c", `exec sh "$0" "$1" "$EXPECT"`, releaseScript, plugin)
	b, readErr := os.ReadFile(filepath.Join(r.dir, releaseRecords))
	if readErr != nil {
		t.Fatal(readErr)
	}
	for line := range strings.Lines(string(b)) {
		if tag, _, ok := strings.Cut(line, " "); ok && tag != "#" {
			ledger = append(ledger, tag)
		}
	}
	return said, strings.Fields(r.git(t, r.dir, "tag", "--list")), ledger, err
}

// TestTheReleaseTagsOnlyVersionFolders: a plugin's folder that is no version (no plugin.json, and a name
// that begins with no digit, as eslint's _pnpm) is passed by, so the release tags and records the version
// beside it alone; a version folder that lacks its plugin.json is not passed by: the run is red, no tag is
// made and no line is recorded.
func TestTheReleaseTagsOnlyVersionFolders(t *testing.T) {
	t.Parallel()
	for _, plugin := range []string{"fixture"} {
		r := newTagsRepo(t, "plugins/fixture/1.0.0/plugin.json", "plugins/fixture/_tests/fixture.json")
		said, tags, ledger, err := r.releaseTags(t, plugin, expected("fixture/v1.0.0"))
		want := []string{"fixture/v1.0.0"}
		if err != nil || !slices.Equal(tags, want) || !slices.Equal(ledger, want) {
			t.Errorf("a folder that is no version, plugin %q: %v, tags %q, ledger %q, want %q in both\n%s", plugin, err, tags, ledger, want, said)
		}
	}

	r := newTagsRepo(t, "plugins/fixture/1.0.0/plugin.json", "plugins/fixture/1.1.0/testdata/case.json")
	said, tags, ledger, err := r.releaseTags(t, "fixture", expected("fixture/v1.0.0", "fixture/v1.1.0"))
	if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, "the plan of fixture/v1.1.0 is red") {
		t.Errorf("a version folder with no plugin.json: %v, tags %q, ledger %q, want a red plan and neither\n%s", err, tags, ledger, said)
	}
}

// listTemplate and expectTemplate are how the release tasks name the values of PLUGIN and EXPECT.
const (
	listTemplate   = `{{default "" .PLUGIN}}`
	expectTemplate = `{{default "" .EXPECT}}`
)

// asTask runs the Taskfile's task in the repository as task fills it: the value written in place of its
// template, in the command's text and in the task's variables of the environment.
func (r tagsRepo) asTask(t *testing.T, name, plugin, expect string) (string, error) {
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
	fill := strings.NewReplacer(listTemplate, plugin, expectTemplate, expect)
	vars := slices.Clone(r.env)
	env, _ := f.Tasks[name]["env"].(map[string]any)
	for key, value := range env {
		s, _ := value.(string)
		vars = append(vars, key+"="+fill.Replace(s))
	}
	return r.sh(t, r.dir, vars, "-c", fill.Replace(text))
}

// TestAQuoteMarkInAReleaseNameRunsNothing: a name that ends a quoting and goes on as a command reaches the
// script as one name, which refuses it, so nothing it says is run. Risk: a task that writes the name into its
// command's text.
func TestAQuoteMarkInAReleaseNameRunsNothing(t *testing.T) {
	t.Parallel()
	for task, refusal := range map[string]string{releaseTask: "release-tags: ", "release-verify": "release-verify: "} {
		r := newTagsRepo(t, "plugins/b/2.0.0/plugin.json")
		said, err := r.asTask(t, task, "b'; : > ran; : '", expected("b/v2.0.0"))
		if _, statErr := os.Stat(filepath.Join(r.dir, "ran")); err == nil || statErr == nil || !strings.HasPrefix(said, refusal) {
			t.Errorf("%s with a quote mark: %v, the planted command ran %t, want a refusal and no run\n%s", task, err, statErr == nil, said)
		}
	}

	r := newTagsRepo(t, "plugins/b/2.0.0/plugin.json")
	said, err := r.asTask(t, releaseTask, "b", "b'; : > ran; : '")
	if _, statErr := os.Stat(filepath.Join(r.dir, "ran")); err == nil || statErr == nil || !strings.HasPrefix(said, "release-tags: ") {
		t.Errorf("a quote mark in the digests: %v, the planted command ran %t, want a refusal and no run\n%s", err, statErr == nil, said)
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
	both := expected("b/v2.0.0", "a-1/v1.0.0")
	said, tags, ledger, err := r.releaseTags(t, "b,a-1", both)
	want := []string{"a-1/v1.0.0", "b/v2.0.0"}
	if err != nil || !slices.Equal(tags, want) || !slices.Equal(ledger, want) {
		t.Fatalf("a list of two: %v, tags %q, ledger %q, want %q in both\n%s", err, tags, ledger, want, said)
	}
	gittest.Write(t, r.dir, map[string]string{releaseRecords: emptyLedger})
	if out, err := r.sh(t, r.dir, r.env, "gate/release-verify.sh", "b,a-1"); err != nil || !strings.Contains(out, "2 tags rebuilt") {
		t.Errorf("the rebuild of a list of two: %v\n%s", err, out)
	}

	for _, plugins := range []string{"a-1,-x,b", "a-1,none,b", "a-1,b,a-1", "a-1,,b", ",a-1", "a-1,", "a-1 b"} {
		r := newTagsRepo(t, files...)
		said, tags, ledger, err := r.releaseTags(t, plugins, both)
		if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.HasPrefix(said, "release-tags: ") {
			t.Errorf("plugins %q: %v, tags %q, ledger %q, want a refusal and neither\n%s", plugins, err, tags, ledger, said)
		}
	}

	r = newTagsRepo(t, "plugins/a-1/1.0.0/plugin.json", "plugins/b/2.0.0/testdata/case.json", "plugins/other/1.0.0/plugin.json")
	said, tags, ledger, err = r.releaseTags(t, "a-1,b,other", expected("a-1/v1.0.0", "b/v2.0.0", "other/v1.0.0"))
	if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, "the plan of b/v2.0.0 is red") {
		t.Errorf("one red plan among green ones: %v, tags %q, ledger %q, want neither\n%s", err, tags, ledger, said)
	}
}

// TestTheReleaseTagsOnlyExpectedDigests: the release expects a digest for each bundle it tags, and the bundles
// planned and the digests expected are the same set: a wrong digest, a bundle with none, a digest for no
// bundle, a list that is not one and no list at all leave no tag and no line.
func TestTheReleaseTagsOnlyExpectedDigests(t *testing.T) {
	t.Parallel()
	files := []string{"plugins/a-1/1.0.0/plugin.json", "plugins/b/2.0.0/plugin.json"}
	da, db := stubDigest("a-1/v1.0.0"), stubDigest("b/v2.0.0")
	off := "1" + db[1:]
	a, b := expected("a-1/v1.0.0"), expected("b/v2.0.0")
	for name, c := range map[string]struct{ expect, says string }{
		"a wrong digest":          {a + ",b/v2.0.0@" + off, "b/v2.0.0 planned sha256:" + db + ", expected sha256:" + off},
		"two digests swapped":     {"a-1/v1.0.0@" + db + ",b/v2.0.0@" + da, "a-1/v1.0.0 planned sha256:" + da + ", expected sha256:" + db},
		"a bundle with none":      {a, "b/v2.0.0 planned and not expected"},
		"a plugin not named":      {a + "," + b + "," + expected("c/v1.0.0"), "of a plugin the release does not name"},
		"another version's":       {a + "," + expected("b/v2.0.1"), "b/v2.0.1 expected and not planned"},
		"no list":                 {"", "no digest is expected"},
		"an empty entry":          {a + ",," + b, "holds an empty entry"},
		"a comma at the end":      {a + "," + b + ",", "holds an empty entry"},
		"a tag twice":             {a + "," + b + "," + b, "b/v2.0.0 is expected twice"},
		"no digest":               {a + ",b/v2.0.0", "is not <name>/v<version>@<64 hex>"},
		"a short digest":          {a + ",b/v2.0.0@" + db[1:], "is not <name>/v<version>@<64 hex>"},
		"the digest with sha256:": {a + ",b/v2.0.0@sha256:" + db, "holds a character"},
		"capital hex":             {a + ",b/v2.0.0@" + strings.ToUpper(db), "holds a character"},
		"a newline":               {a + "\n" + b, "holds a character"},
		"a space":                 {a + " " + b, "holds a character"},
		"no version":              {a + ",b@" + db, "is not <name>/v<version>@<64 hex>"},
	} {
		r := newTagsRepo(t, files...)
		said, tags, ledger, err := r.releaseTags(t, "a-1,b", c.expect)
		if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, c.says) {
			t.Errorf("%s: %v, tags %q, ledger %q, want a refusal that says %q and neither\n%s", name, err, tags, ledger, c.says, said)
		}
	}
}
