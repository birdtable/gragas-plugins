package main

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestTheRecordInputsAreTheBuiltFiles: a recording stands for a package only where it was made over the very
// files build writes for it, path and bytes. So each folder a record call brings for a build case holds that
// case's built files and no other, and the call names them: a change of the build shows here.
func TestTheRecordInputsAreTheBuiltFiles(t *testing.T) {
	t.Parallel()
	load := func(into any, parts ...string) {
		b, err := os.ReadFile(filepath.Join(append([]string{bundle, "testdata"}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, into); err != nil {
			t.Fatal(err)
		}
	}
	var record struct {
		Calls []struct {
			Op     string   `json:"op"`
			Config []string `json:"config"`
			Folder string   `json:"folder"`
		} `json:"calls"`
	}
	load(&record, "record.json")
	for folder, cases := range map[string][]string{
		"11-build": {"11-build"},
		"17-build": {"17-build", "21-build"},
		"23-build": {"23-build"},
		"29-build": {"29-build"},
	} {
		dir := filepath.Join(bundle, "testdata", "record", folder)
		var held []string
		if err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			rel, err := filepath.Rel(dir, p)
			held = append(held, filepath.ToSlash(rel))
			return err
		}); err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			var response struct {
				Ok struct {
					Files []struct {
						Path   string `json:"path"`
						Folder string `json:"folder"`
						Role   string `json:"role"`
						Text   string `json:"text"`
					} `json:"files"`
				} `json:"ok"`
			}
			load(&response, "cases", c, "response.json")
			var built []string
			for _, f := range response.Ok.Files {
				if f.Role != "built" || f.Folder != "" {
					continue
				}
				built = append(built, f.Path)
				name := filepath.Join(dir, filepath.FromSlash(f.Path))
				got, err := os.ReadFile(name)
				if errors.Is(err, fs.ErrNotExist) {
					got, err = os.ReadFile(name + ".planted")
				}
				if err != nil || string(got) != f.Text {
					t.Errorf("%s: %s is not the file case %s builds (%v)", folder, f.Path, c, err)
				}
			}
			if len(built) == 0 || len(built) != len(held) {
				t.Errorf("%s holds %q, and case %s builds %q", folder, held, c, built)
			}
			named := false
			for _, call := range record.Calls {
				named = named || call.Op == "entries" && call.Folder == folder && slices.Equal(call.Config, built)
			}
			if !named {
				t.Errorf("%s: no entries call of record.json takes %q from this folder", folder, built)
			}
		}
	}
}
