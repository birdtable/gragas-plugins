package main

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const folderCalls = `{"tool":"a-tool","version":"1.2.3","calls":[{"op":"entries","config":["a.toml"],"folder":"one"},` +
	`{"op":"entries","config":["a.toml"],"folder":"two"}]}`

const folderRecord = "plugins/a/3.0.0/testdata/record/"

// folderTree is a sound tree whose two calls each bring their own a.toml, one of them planted, beside a
// shared src/x.
func folderTree(change map[string]string) map[string]string {
	files := map[string]string{
		"plugins/a/3.0.0/testdata/record.json": folderCalls,
		folderRecord + "one/a.toml":            "first",
		folderRecord + "two/a.toml.planted":    "second",
		folderRecord + "two/sub/b":             "below",
	}
	for name, text := range change {
		files[name] = text
	}
	return files
}

// sound is tree with no a.toml beside the folders, which theirs would land on.
func sound(t *testing.T, change map[string]string) string {
	t.Helper()
	root := tree(t, folderTree(change))
	if _, kept := change[folderRecord+"a.toml"]; !kept {
		if err := os.Remove(filepath.Join(root, filepath.FromSlash(folderRecord+"a.toml"))); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestACallsFolderIsOnePlainName: a folder a call names is one below testdata/record/, so no path out of it
// and nothing a program would read as a flag; a link is refused with every other link of the bundle.
func TestACallsFolderIsOnePlainName(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"/etc", "..", ".", "../record", "one/sub", `one\\sub`, "-one", ".git"} {
		calls := strings.Replace(folderCalls, `"folder":"one"`, `"folder":"`+name+`"`, 1)
		root := sound(t, map[string]string{"plugins/a/3.0.0/testdata/record.json": calls})
		if _, err := readPlan(root, "a"); err == nil || !strings.Contains(err.Error(), "not one plain folder name") {
			t.Errorf("folder %q: got %v", name, err)
		}
	}
	calls := strings.Replace(folderCalls, `"folder":"one"`, `"folder":"none"`, 1)
	root := sound(t, map[string]string{"plugins/a/3.0.0/testdata/record.json": calls})
	if _, err := readPlan(root, "a"); err == nil || !strings.Contains(err.Error(), "no file below it") {
		t.Errorf("a folder with no file: got %v", err)
	}
	root = sound(t, nil)
	record := filepath.Join(root, filepath.FromSlash(folderRecord))
	if err := os.Symlink(filepath.Join(record, "one"), filepath.Join(record, "link")); err != nil {
		t.Skipf("this system makes no link: %v", err)
	}
	if _, err := readPlan(root, "a"); err == nil || !strings.Contains(err.Error(), "is a symlink") {
		t.Errorf("a link: got %v", err)
	}
}

// TestACallNamesItsOwnFoldersFiles: a call names the shared inputs and its folder's, and no other folder's.
func TestACallNamesItsOwnFoldersFiles(t *testing.T) {
	t.Parallel()
	p, err := readPlan(sound(t, nil), "a")
	if err != nil {
		t.Fatal(err)
	}
	slices.Sort(p.Folders["two"])
	if !slices.Equal(p.Inputs, []string{"src/x"}) || !slices.Equal(p.Folders["one"], []string{"a.toml"}) ||
		!slices.Equal(p.Folders["two"], []string{"a.toml", "sub/b"}) {
		t.Fatalf("the inputs are %q and %q", p.Inputs, p.Folders)
	}
	for _, name := range []string{"sub/b", "two/a.toml", "one/a.toml"} {
		calls := strings.Replace(folderCalls, `["a.toml"],"folder":"one"`, `["`+name+`"],"folder":"one"`, 1)
		root := sound(t, map[string]string{"plugins/a/3.0.0/testdata/record.json": calls})
		if _, err := readPlan(root, "a"); err == nil || !strings.Contains(err.Error(), "no file of testdata/record/") {
			t.Errorf("%q: got %v", name, err)
		}
	}
}

// TestAFoldersFileLandsOnNoOther: a folder's file would else replace a shared input or the job's settings.
func TestAFoldersFileLandsOnNoOther(t *testing.T) {
	t.Parallel()
	for name, change := range map[string]map[string]string{
		"a shared name":          {folderRecord + "a.toml": "shared"},
		"in another case":        {folderRecord + "one/SRC/X": "another case"},
		"a shared folder's name": {folderRecord + "one/src": "a file where src/ is"},
		"below a shared file":    {folderRecord + "one/src/x/y": "below a file"},
		"the settings":           {folderRecord + "one/settings.json": "{}"},
	} {
		if _, err := readPlan(sound(t, change), "a"); err == nil || !strings.Contains(err.Error(), "would land on") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestAFoldersFilesAreLookedAtByTheirNamesAtTheRoot: an npm tool's install is guarded by the name a file gets
// in the project, so a folder brings no .npmrc and no lock to the root.
func TestAFoldersFilesAreLookedAtByTheirNamesAtTheRoot(t *testing.T) {
	t.Parallel()
	for _, name := range []string{".npmrc", "package-lock.json", "npm-shrinkwrap.json", "node_modules/a/index.js"} {
		change := npmTree("a.json")
		change["plugins/a/3.0.0/testdata/record.json"] = folderCalls
		change[folderRecord+"one/"+name] = "x"
		if _, err := readPlan(sound(t, change), "a"); err == nil || !strings.Contains(err.Error(), "where the pinned install does") {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

// TestAFoldersFilesAreGoneAfterItsCall: each call sees its own folder's files at the project's root and none
// of the call before, also where a call failed; a file the project already holds is not written over.
func TestAFoldersFilesAreGoneAfterItsCall(t *testing.T) {
	t.Parallel()
	root := sound(t, nil)
	p, err := readPlan(root, "a")
	if err != nil {
		t.Fatal(err)
	}
	bundle, work := filepath.Join(root, filepath.FromSlash(p.Bundle)), t.TempDir()
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join(work, filepath.FromSlash(name)))
		if errors.Is(err, fs.ErrNotExist) {
			return ""
		}
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	failed := errors.New("the call failed")
	for _, c := range []struct {
		call     call
		a, below string
		want     error
	}{
		{p.Calls.Calls[1], "second", "below", failed},
		{p.Calls.Calls[0], "first", "", nil},
		{call{}, "", "", nil},
	} {
		err := inFolder(work, bundle, p, c.call, func() error {
			if a, below := read("a.toml"), read("sub/b"); a != c.a || below != c.below {
				t.Errorf("folder %q: the call sees %q and %q", c.call.Folder, a, below)
			}
			return c.want
		})
		if !errors.Is(err, c.want) {
			t.Fatalf("folder %q: %v", c.call.Folder, err)
		}
		if left, err := os.ReadDir(work); err != nil || len(left) != 0 {
			t.Fatalf("folder %q left %v (%v)", c.call.Folder, left, err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "a.toml"), []byte("installed"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = inFolder(work, bundle, p, p.Calls.Calls[0], func() error {
		t.Error("the call ran")
		return nil
	})
	if !errors.Is(err, fs.ErrExist) || read("a.toml") != "installed" {
		t.Errorf("a file that was there: %v, and it holds %q", err, read("a.toml"))
	}
}
