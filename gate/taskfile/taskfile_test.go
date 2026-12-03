// Package taskfile holds the repository's Taskfile.yml to Go.
package taskfile

import (
	"path/filepath"
	"testing"

	"github.com/birdtable/go-testkit/taskfile"
)

// TestTheTaskfileCallsGo is red on a command of Taskfile.yml that keeps logic in shell and has no line
// in taskfile-exceptions.txt, and on a line there that names no such command. It does not read the
// scripts under gate/ that a command runs.
func TestTheTaskfileCallsGo(t *testing.T) {
	t.Parallel()
	taskfile.Check(t, filepath.Join("..", ".."))
}
