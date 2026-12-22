package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"time"
)

// cooling is how old the newest release a new lock may take has to be.
const cooling = 7 * 24 * time.Hour

// npm runs npm in dir.
func npm(dir string, args ...string) error {
	_, err := run(dir, nil, "npm", args...)
	return err
}

// writeLock makes the npm lock of tools/<tool>/package.json as it stood at before, and puts the two files in
// out. No package's code runs, no release younger than 7 days is taken, and the tree is not written.
func writeLock(root, tool, before, out string, now time.Time, npm func(dir string, args ...string) error) error {
	if err := hosted(); err != nil {
		return err
	}
	at, err := time.Parse(time.RFC3339, before)
	if err != nil {
		return fmt.Errorf("before %q is no RFC 3339 time, such as 2026-01-02T15:04:05Z", before)
	}
	if now.Sub(at) < cooling {
		return fmt.Errorf("before %s is younger than 7 days", before)
	}
	// The name is matched against the folders, so it is no path.
	tools, err := os.ReadDir(filepath.Join(root, "tools"))
	if err != nil {
		return err
	}
	if !slices.ContainsFunc(tools, func(e os.DirEntry) bool { return e.IsDir() && e.Name() == tool }) {
		return fmt.Errorf("%q is no folder of tools/", tool)
	}
	dir, err := os.MkdirTemp("", "plugin-record-lock-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(dir) }()
	if _, err := copyFile(filepath.Join(root, "tools", tool, "package.json"), filepath.Join(dir, "package.json")); err != nil {
		return err
	}
	if err := npm(dir, "install", "--package-lock-only", "--ignore-scripts", "--no-audit", "--no-fund",
		"--before="+before, "--registry="+registry); err != nil {
		return err
	}
	_, errManifest := copyFile(filepath.Join(dir, "package.json"), filepath.Join(out, "package.json"))
	_, errLock := copyFile(filepath.Join(dir, "package-lock.json"), filepath.Join(out, "package-lock.json"))
	return errors.Join(errManifest, errLock)
}
