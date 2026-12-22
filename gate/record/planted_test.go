package main

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestAPlantedInputTakesItsOwnName: go.mod.planted is named, and placed, as go.mod, and a folder holding
// both is refused.
func TestAPlantedInputTakesItsOwnName(t *testing.T) {
	t.Parallel()
	bundle := t.TempDir()
	from := filepath.Join(bundle, "testdata", "record")
	write := func(name, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Join(from, "src"), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(from, "src", name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod"+planted, "module example.test/app\n")
	got, err := readInputs(from)
	if err != nil || !slices.Equal(got, []string{"src/go.mod"}) {
		t.Fatalf("got %v, %v", got, err)
	}
	work := t.TempDir()
	if err := project(work, bundle, plan{Inputs: got}, "tool"); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(work, "src", "go.mod"))
	if err != nil || string(b) != "module example.test/app\n" {
		t.Fatalf("placed %q, %v", b, err)
	}
	write("go.mod", "module other\n")
	if _, err := readInputs(from); err == nil {
		t.Fatal("go.mod beside go.mod" + planted + " was not refused")
	}
}
