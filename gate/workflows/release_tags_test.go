package workflows

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// planStub stands in for gate/release.sh in the throwaway repository: plan prints the line release-tags.sh
// reads, and is red for a folder with no manifest.json, as the real one is. It builds nothing.
const planStub = `#!/bin/sh
set -eu
[ "$1" = plan ] || exit 2
folder="plugins/${2%%/*}/${2#*/v}"
[ -f "$folder/manifest.json" ] || { echo "release: $folder holds no manifest.json" >&2; exit 1; }
echo "release: plan: $2 at $(git rev-parse HEAD): bundle: sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
`

// tagsRepo is a throwaway repository with a bare origin of its own, this tree's release-tags.sh, the stub
// plan, an empty ledger and one commit that holds files. Its git reads no setting of the caller's.
type tagsRepo struct {
	dir string
	env []string
}

func newTagsRepo(t *testing.T, files ...string) tagsRepo {
	t.Helper()
	r := tagsRepo{dir: t.TempDir()}
	for _, v := range os.Environ() {
		if !strings.HasPrefix(v, "GIT_") {
			r.env = append(r.env, v)
		}
	}
	r.env = append(r.env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
	contents := map[string]string{releaseScript: read(t, releaseScript), "gate/release.sh": planStub, releaseRecords: "# the ledger\n"}
	for _, f := range files {
		contents[f] = "{}\n"
	}
	for name, text := range contents {
		p := filepath.Join(r.dir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	origin := t.TempDir()
	r.git(t, "init", "-q", "--bare", origin)
	r.git(t, "init", "-q")
	r.git(t, "remote", "add", "origin", origin)
	r.git(t, "add", "-A")
	r.git(t, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "-q", "-m", "a tree")
	return r
}

func (r tagsRepo) git(t *testing.T, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir, cmd.Env = r.dir, r.env
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return string(out)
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
	return string(out), strings.Fields(r.git(t, "tag", "--list")), ledger, err
}

// TestTheReleaseTagsOnlyVersionFolders: a plugin's folder that is no version (no manifest.json, and a name
// that begins with no digit, as eslint's _pnpm) is passed by, so the release tags and records the version
// beside it alone; a version folder that lacks its manifest is not passed by: the run is red, no tag is
// made and no line is recorded.
func TestTheReleaseTagsOnlyVersionFolders(t *testing.T) {
	t.Parallel()
	for _, plugin := range []string{"", "fixture"} {
		r := newTagsRepo(t, "plugins/fixture/1.0.0/manifest.json", "plugins/fixture/_tests/fixture.json")
		said, tags, ledger, err := r.releaseTags(t, plugin)
		want := []string{"fixture/v1.0.0"}
		if err != nil || !slices.Equal(tags, want) || !slices.Equal(ledger, want) {
			t.Errorf("a folder that is no version, plugin %q: %v, tags %q, ledger %q, want %q in both\n%s", plugin, err, tags, ledger, want, said)
		}
	}

	r := newTagsRepo(t, "plugins/fixture/1.0.0/manifest.json", "plugins/fixture/1.1.0/testdata/case.json")
	said, tags, ledger, err := r.releaseTags(t, "fixture")
	if err == nil || len(tags) != 0 || len(ledger) != 0 || !strings.Contains(said, "the plan of fixture/v1.1.0 is red") {
		t.Errorf("a version folder with no manifest: %v, tags %q, ledger %q, want a red plan and neither\n%s", err, tags, ledger, said)
	}
}
