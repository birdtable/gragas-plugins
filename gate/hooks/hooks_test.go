package hooks

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// root is the repository's root, two folders up from this module's.
var root = filepath.Join("..", "..")

// allowFile is the allowlist: comment lines, then one line a file, its path under hooks/ and its digest.
const allowFile = "gate/hooks.allow"

// hooksDir is the folder task hooks installs from origin/main.
const hooksDir = "hooks"

// prefix is the digest's form, as a manifest's wasm line writes it.
const prefix = "sha256:"

// sum is b's sha256 in the prefixed form.
func sum(b []byte) string {
	s := sha256.Sum256(b)
	return prefix + hex.EncodeToString(s[:])
}

// allowed is the allowlist's text read as path to digest, or the lines that do not read: a line that is
// not two fields, a digest not in the prefixed form, a path twice or a list of no file.
func allowed(text string) (map[string]string, []string) {
	list := map[string]string{}
	var bad []string
	for i, l := range strings.Split(text, "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		switch {
		case len(f) != 2:
			bad = append(bad, fmt.Sprintf("%s:%d is not a path and a digest: %q", allowFile, i+1, l))
		case !isDigest(f[1]):
			bad = append(bad, fmt.Sprintf("%s:%d holds %q for %s, not %s and 64 lower-case hex digits", allowFile, i+1, f[1], f[0], prefix))
		case list[f[0]] != "":
			bad = append(bad, fmt.Sprintf("%s:%d names %s a second time", allowFile, i+1, f[0]))
		default:
			list[f[0]] = f[1]
		}
	}
	if len(list) == 0 && len(bad) == 0 {
		bad = append(bad, allowFile+" names no file, and hooks/ holds the two hooks task hooks arms")
	}
	return list, bad
}

// isDigest is whether s is the prefix and 64 lower-case hex digits.
func isDigest(s string) bool {
	h, ok := strings.CutPrefix(s, prefix)
	return ok && len(h) == 64 && strings.Trim(h, "0123456789abcdef") == ""
}

// problems holds files, each file of hooks/ by its path under it and its bytes, and odd, each entry of
// hooks/ that is no regular file nor folder (a link, a pipe), to the allowlist's text. Each problem
// names its file: one the list lacks, one the list names that is gone, one whose digest is not its
// line's, and every odd entry, since git would run a link to anywhere.
func problems(files map[string][]byte, odd []string, allow string) []string {
	list, bad := allowed(allow)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		got := sum(files[name])
		switch want, ok := list[name]; {
		case !ok:
			bad = append(bad, fmt.Sprintf("%s/%s is added: %s does not name it (its digest is %s); a change to hooks/ needs the gate lead's ruling, and its line in the same change", hooksDir, name, allowFile, got))
		case got != want:
			bad = append(bad, fmt.Sprintf("%s/%s is changed: it is %s and %s holds %s; a change to hooks/ needs the gate lead's ruling, and its line in the same change", hooksDir, name, got, allowFile, want))
		}
	}
	for _, name := range slices.Sorted(maps.Keys(list)) {
		if _, ok := files[name]; !ok {
			bad = append(bad, fmt.Sprintf("%s/%s is removed: %s names it and the tree does not hold it; take its line off in the same change", hooksDir, name, allowFile))
		}
	}
	for _, name := range odd {
		bad = append(bad, fmt.Sprintf("%s/%s is no regular file: git runs what a link points at, so hooks/ holds regular files alone", hooksDir, name))
	}
	return bad
}

// inTree is every file under dir by its slash path under it, with its bytes, and every entry that is
// neither a regular file nor a folder. It reads the disk, not git's index, so an untracked file is held to
// the list too, though task hooks installs only what origin/main's commit holds. It skips no folder: a file
// anywhere under hooks/ is one a hook can run.
func inTree(t *testing.T, dir string) (map[string][]byte, []string) {
	t.Helper()
	files := map[string][]byte{}
	var odd []string
	var under func(rel string)
	under = func(rel string) {
		entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			name := path.Join(rel, e.Name())
			switch {
			case e.IsDir():
				under(name)
			case e.Type().IsRegular():
				data, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(name)))
				if err != nil {
					t.Fatal(err)
				}
				files[name] = data
			default:
				odd = append(odd, name)
			}
		}
	}
	under(".")
	return files, odd
}

// readAllow is the tree's allowlist.
func readAllow(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(allowFile)))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// TestHooksHoldToTheAllowlist holds the tree's hooks/ to gate/hooks.allow, red on each file added,
// removed or changed against it, naming the file.
func TestHooksHoldToTheAllowlist(t *testing.T) {
	t.Parallel()
	files, odd := inTree(t, filepath.Join(root, hooksDir))
	for _, p := range problems(files, odd, readAllow(t)) {
		t.Error(p)
	}
}

// TestAChangedHookIsRedAgainstTheAllowlist plants each change the test exists for, in a hooks/ of the
// test's own built from the tree's: a new file, a changed byte in an existing hook, a hook removed and a
// file in a folder under hooks/. The clean control, the copy as it is, is green against the tree's
// allowlist; so is each plant once its line is written. An entry that is no regular file is red, and a
// malformed list is red whatever hooks/ holds.
func TestAChangedHookIsRedAgainstTheAllowlist(t *testing.T) {
	t.Parallel()
	allow := readAllow(t)
	tree, odd := inTree(t, filepath.Join(root, hooksDir))
	if len(odd) != 0 || len(tree) == 0 {
		t.Fatalf("the tree's hooks/ is no clean control: files %d, odd %v", len(tree), odd)
	}
	names := slices.Sorted(maps.Keys(tree))
	copyTo := func(t *testing.T) string {
		t.Helper()
		dir := t.TempDir()
		for n, b := range tree {
			if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(n)), b, 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	check := func(t *testing.T, dir, allow string) string {
		t.Helper()
		files, odd := inTree(t, dir)
		return strings.Join(problems(files, odd, allow), "\n")
	}

	if got := check(t, copyTo(t), allow); got != "" {
		t.Fatalf("the clean control is red:\n%s", got)
	}

	first := names[0]
	changed := append(append([]byte{}, tree[first]...), '\n')
	for name, plant := range map[string]struct {
		edit func(t *testing.T, dir string)
		want []string
		line string // the allowlist line that makes the plant green, when there is one
	}{
		"a new file": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, "post-checkout"), []byte("echo planted\n"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/post-checkout is added", sum([]byte("echo planted\n"))},
			line: "post-checkout " + sum([]byte("echo planted\n")),
		},
		"a changed byte": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.WriteFile(filepath.Join(dir, first), changed, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/" + first + " is changed", sum(changed), sum(tree[first])},
		},
		"a hook removed": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.Remove(filepath.Join(dir, first)); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/" + first + " is removed"},
		},
		"a file in a folder": {
			edit: func(t *testing.T, dir string) {
				t.Helper()
				if err := os.MkdirAll(filepath.Join(dir, "lib"), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "lib", "run.sh"), []byte("x"), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			want: []string{"hooks/lib/run.sh is added"},
			line: "lib/run.sh " + sum([]byte("x")),
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := copyTo(t)
			plant.edit(t, dir)
			got := check(t, dir, allow)
			if got == "" {
				t.Fatalf("%s is green against the allowlist", name)
			}
			for _, w := range plant.want {
				if !strings.Contains(got, w) {
					t.Errorf("%s says:\n%s\nwant %q in it", name, got, w)
				}
			}
			if plant.line != "" {
				if again := check(t, dir, allow+plant.line+"\n"); again != "" {
					t.Errorf("%s with its line written is still red:\n%s", name, again)
				}
			}
		})
	}

	// A link in place of a hook, given to problems as the reader reports one: CI runs on Windows, where
	// making a link needs a right the runner may lack, and a skip there is red.
	t.Run("a link in place of a hook", func(t *testing.T) {
		t.Parallel()
		files := maps.Clone(tree)
		delete(files, first)
		got := strings.Join(problems(files, []string{first}, allow), "\n")
		for _, w := range []string{"hooks/" + first + " is no regular file", "hooks/" + first + " is removed"} {
			if !strings.Contains(got, w) {
				t.Errorf("a link says:\n%s\nwant %q in it", got, w)
			}
		}
	})

	// Each malformed list is the whole list for the copy, every hook named rightly, with one line broken:
	// so the parser's own line is what makes it red, and each case asserts that line.
	whole := func(broken string) string {
		var b strings.Builder
		for _, n := range names {
			if n == first {
				b.WriteString(broken + "\n")
				continue
			}
			b.WriteString(n + " " + sum(tree[n]) + "\n")
		}
		return b.String()
	}
	line := first + " " + sum(tree[first])
	if got := check(t, copyTo(t), whole(line)); got != "" {
		t.Fatalf("the whole list, unbroken, is red:\n%s", got)
	}
	hexOf := strings.TrimPrefix(sum(tree[first]), prefix)
	notDigest := "not " + prefix + " and 64 lower-case hex digits"
	for name, c := range map[string]struct{ list, want string }{
		"no line":        {"# only a comment\n", allowFile + " names no file"},
		"one field":      {whole(first), "is not a path and a digest"},
		"a short digest": {whole(first + " " + prefix + "abcd"), notDigest},
		"no prefix":      {whole(first + " " + hexOf), notDigest},
		"upper-case hex": {whole(first + " " + prefix + strings.ToUpper(hexOf)), notDigest},
		"a path twice":   {whole(line) + line + "\n", "names " + first + " a second time"},
		"three fields":   {whole(line + " extra"), "is not a path and a digest"},
	} {
		if got := check(t, copyTo(t), c.list); !strings.Contains(got, c.want) {
			t.Errorf("an allowlist with %s says:\n%s\nwant %q in it", name, got, c.want)
		}
	}
}
