package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// write stands for gragas plugin record, which names a step's raw files by round and step, after the case's name.
func write(t *testing.T, recordings, name, text string) {
	t.Helper()
	file := filepath.Join(recordings, "1.2.3", filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestEachCallKeepsItsOwnRawFiles(t *testing.T) {
	recordings := t.TempDir()
	out := []string{"one finding", ""}
	i := 0
	err := recordCalls(recordings, []call{{Op: "findings"}, {Op: "findings"}}, func(call) error {
		write(t, recordings, "1-0.stdout", out[i])
		write(t, recordings, "1-0.files/report.json", out[i])
		i++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for folder, want := range map[string]string{"call-1-findings": out[0], "call-2-findings": out[1]} {
		for _, name := range []string{"1-0.stdout", "1-0.files/report.json"} {
			got, err := os.ReadFile(filepath.Join(recordings, "1.2.3", folder, filepath.FromSlash(name)))
			if err != nil || string(got) != want {
				t.Errorf("%s/%s: %q, %v; want %q", folder, name, got, err, want)
			}
		}
	}
}

// A raw file that carries its case's name is kept by its round and step, as the tests of a bundle read it.
func TestARawFileNamedByItsCaseIsKept(t *testing.T) {
	recordings := t.TempDir()
	for _, name := range []string{"61-findings-0-0.stdout", "61-findings-0-0.files/report.json"} {
		write(t, recordings, name, "one")
	}
	if err := keep(recordings, "call-1-findings", map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"0-0.stdout", "0-0.files/report.json"} {
		got, err := os.ReadFile(filepath.Join(recordings, "1.2.3", "call-1-findings", filepath.FromSlash(name)))
		if err != nil || string(got) != "one" {
			t.Errorf("%s: %q, %v", name, got, err)
		}
	}
}

func TestARawFileWrittenTwiceIsAnError(t *testing.T) {
	recordings := t.TempDir()
	written := map[string]bool{}
	write(t, recordings, "0-0.stdout", "first")
	if err := keep(recordings, "call-1-entries", written); err != nil {
		t.Fatal(err)
	}
	write(t, recordings, "0-0.stdout", "second")
	if err := keep(recordings, "call-1-entries", written); err == nil {
		t.Fatal("the second write of one file passed")
	}
	got, err := os.ReadFile(filepath.Join(recordings, "1.2.3", "call-1-entries", "0-0.stdout"))
	if err != nil || string(got) != "first" {
		t.Errorf("the first file: %q, %v", got, err)
	}
}

func TestARecordingOfAnEarlierRunIsRefused(t *testing.T) {
	if err := refuseHeld(filepath.Join(t.TempDir(), "none")); err != nil {
		t.Fatalf("no recordings yet: %v", err)
	}
	for _, name := range []string{"0-0.stdout", "1-0.files/report.json", "call-1-findings/0-0.stdout"} {
		recordings := t.TempDir()
		write(t, recordings, name, "held")
		if err := refuseHeld(recordings); err == nil || !strings.Contains(err.Error(), "1.2.3/"+name) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
