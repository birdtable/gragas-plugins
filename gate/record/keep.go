package main

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// rawName is a raw file as gragas plugin record names it, below a tool version's folder: by the round and the step,
// after the name of the case it was recorded for. The round, the step and the ending are kept.
var rawName = regexp.MustCompile(`^(?:[0-9]+-[a-z]+-)?([0-9]+-[0-9]+\.(?:stdout|stderr|exit|files))$`)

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
// that written already holds is an error, and the first one stays.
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
			raw := rawName.FindStringSubmatch(e.Name())
			if raw == nil {
				continue
			}
			to := filepath.Join(version, name, raw[1])
			if written[to] {
				return fmt.Errorf("%s/%s/%s would be written twice", v.Name(), name, raw[1])
			}
			written[to] = true
			if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
				return err
			}
			if err := os.Rename(filepath.Join(version, e.Name()), to); err != nil {
				return err
			}
		}
	}
	return nil
}

// refuseHeld refuses a bundle that already holds a recording file, flat or in a call folder. A flat one
// would be moved and then missing for collect; a call folder of another list of calls would stay and
// look like one of today.
func refuseHeld(recordings string) error {
	err := filepath.WalkDir(recordings, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		return fmt.Errorf("%s is a recording of an earlier run: remove the old recordings in the branch's commit first", filepath.ToSlash(file))
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}
