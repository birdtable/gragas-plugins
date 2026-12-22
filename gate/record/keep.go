package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// rawName is a raw file as gragas plugin record names it, below a tool version's folder: by the round and
// the step alone, so the next call of a bundle writes the same name.
var rawName = regexp.MustCompile(`^[0-9]+-[0-9]+\.(stdout|stderr|exit|files)$`)

// recordCalls records each call in turn and moves what it wrote to a folder of its own,
// recordings/<tool version>/call-<number in record.json>-<op>, before the next call runs.
func recordCalls(recordings string, all []call, record func(call) error) error {
	written := map[string]bool{}
	for i, c := range all {
		if err := record(c); err != nil {
			return err
		}
		if err := keep(recordings, fmt.Sprintf("call-%d-%s", i+1, c.Op), written); err != nil {
			return err
		}
	}
	return nil
}

// keep moves the raw files directly below each tool version's folder into its folder called name. A file
// that written already holds is an error, and the first one stays. One left by an earlier run is replaced.
func keep(recordings, name string, written map[string]bool) error {
	versions, err := os.ReadDir(recordings)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, v := range versions {
		if !v.IsDir() {
			continue
		}
		version := filepath.Join(recordings, v.Name())
		entries, err := os.ReadDir(version)
		if err != nil {
			return err
		}
		for _, e := range entries {
			if !rawName.MatchString(e.Name()) {
				continue
			}
			to := filepath.Join(version, name, e.Name())
			if written[to] {
				return fmt.Errorf("%s/%s/%s would be written twice", v.Name(), name, e.Name())
			}
			written[to] = true
			if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
				return err
			}
			if err := os.RemoveAll(to); err != nil {
				return err
			}
			if err := os.Rename(filepath.Join(version, e.Name()), to); err != nil {
				return err
			}
		}
	}
	return nil
}
