package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path"
	"path/filepath"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A build's files read back as the entries that were asked for: every entry asked for and not off is on with the same
// value, options and severity, and no other key is on unless it was on trial or plugin.json names it as one syncpack turns
// on by itself. A line of not_done excuses nothing. Only a plain case is read, one with no
// own lines, left_out, level, changed or shown, and each package by itself.
func TestABuildReadsBackAsItWasAsked(t *testing.T) {
	var manifest struct {
		Build struct {
			Readback struct {
				Defaults []string `json:"defaults"`
			} `json:"readback"`
		} `json:"build"`
	}
	decode(t, filepath.Join(bundle, "plugin.json"), &manifest)
	cases, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*-build"))
	if err != nil {
		t.Fatal(err)
	}
	read := 0
	for _, dir := range cases {
		var request struct {
			Body wire.BuildRequest `json:"body"`
		}
		var response struct {
			OK *wire.BuildResponse `json:"ok"`
		}
		decode(t, filepath.Join(dir, "request.json"), &request)
		decode(t, filepath.Join(dir, "response.json"), &response)
		b := request.Body
		if response.OK == nil || len(b.LeftOut)+len(b.Level)+len(b.Changed)+len(b.Shown)+len(b.Own) > 0 {
			continue
		}
		read++
		for _, pkg := range b.Packages {
			config := []wire.Config{}
			for _, f := range response.OK.Files {
				folder := path.Dir(f.Path)
				if folder == "." {
					folder = ""
				}
				if f.Role == wire.RoleBuilt && folder == pkg.Folder {
					config = append(config, conf(f.Path, f.Text))
				}
			}
			where := dir + " [" + pkg.Folder + "]"
			back, err := Syncpack{}.Entries(wire.EntriesRequest{Gathered: gathered(config, ran(0, probed, "", false)), Target: "source"})
			if err != nil {
				t.Fatalf("%s: %v", where, err)
			}
			on := map[string]wire.Entry{}
			for _, e := range back.Entries {
				if e.On {
					on[e.Key] = e
				}
			}
			asked := map[string]bool{}
			for _, want := range pkg.Entries {
				asked[want.Key] = true
				if want.Off || want.Trial {
					continue
				}
				got, ok := on[want.Key]
				switch {
				case !ok:
					t.Errorf("%s: %s is asked for and not read back", where, want.Key)
				case got.Severity != want.Severity:
					t.Errorf("%s: %s is read back as %q and asked as %q", where, want.Key, got.Severity, want.Severity)
				case !same(t, got.Value, want.Value) || !same(t, got.Options, want.Options):
					t.Errorf("%s: %s is read back with another value or options", where, want.Key)
				}
			}
			for key := range on {
				if !asked[key] && !slices.Contains(manifest.Build.Readback.Defaults, key) {
					t.Errorf("%s: %s is read back and not asked for", where, key)
				}
			}
		}
	}
	if read == 0 {
		t.Fatal("no build case was read back")
	}
}

func decode(t *testing.T, path string, into any) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, into); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}

func same(t *testing.T, a, b any) bool {
	t.Helper()
	x, err := json.Marshal(a)
	if err != nil {
		t.Fatal(err)
	}
	y, err := json.Marshal(b)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(x, y)
}
