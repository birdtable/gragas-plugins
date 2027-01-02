package main

import (
	"fmt"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const (
	gitProgram = "git"
	// noHooks is written out, since a word of an argv holds {null} alone and never inside it.
	noHooks = "core.hooksPath=/dev/null"
	// maxStream is the most a step takes on its input.
	maxStream = 1 << 20

	gitRound    = 1
	dangerRound = 2
)

// gitNamed are the steps of gitSteps, by the names a run that did not happen gives them.
var gitNamed = []string{"git init", "git fast-import", "git rev-parse"}

// gitSteps make the example's repository in the scratch folder from the stream. No word of theirs comes from the
// example. Every call after init names the repository, so that none above the folder is found.
func gitSteps(stream []byte) []wire.Step {
	step := func(in *wire.Bytes, argv ...string) wire.Step {
		return wire.Step{Run: &wire.Run{Program: gitProgram, Level: wire.LevelIsolated, Argv: append([]string{"-c", noHooks}, argv...), Stdin: in}}
	}
	return []wire.Step{
		step(nil, "init", "--quiet", "--template=", "--object-format=sha1", "--initial-branch=main"),
		step(&wire.Bytes{Data: stream}, "--git-dir=.git", "fast-import", "--quiet", "--done"),
		// HEAD is what Danger reads, and not main by its name.
		step(nil, "--git-dir=.git", "rev-parse", "main~1", "HEAD"),
	}
}

// example is the repository of the example file that was read.
func example(have []wire.Result, name string) (stream []byte, base, head string, err error) {
	before, after, err := sides(have, name)
	if err != nil {
		return nil, "", "", err
	}
	stream, base, head, err = repository(map[string]string{name: before}, map[string]string{name: after})
	if err == nil && len(stream) > maxStream {
		err = plugin.Refusedf("/body/fixtures", "the two documents of %s are more than git takes in one step", name)
	}
	return stream, base, head, err
}

// runAt is the result of the run at a round and a step, or nil.
func runAt(have []wire.Result, round, step int) *wire.Result {
	for i := range have {
		if h := &have[i]; h.Kind == wire.KindRun && h.Round == round && h.Step == step {
			return h
		}
	}
	return nil
}

// notMade says why git did not make the repository of the two commits base and head, and is "" where it did.
func notMade(have []wire.Result, dir, base, head string) string {
	for i, name := range gitNamed {
		r := runAt(have, gitRound, i)
		switch {
		case r == nil:
			return name + " was not run"
		case r.Cut != nil && *r.Cut:
			return name + " was cut short"
		case r.Exit == nil || *r.Exit != 0:
			why := name + " failed"
			if r.Exit != nil {
				why = fmt.Sprintf("%s exited %d", name, *r.Exit)
			}
			if r.Stderr != nil {
				if line, _, _ := strings.Cut(strings.TrimSpace(r.Stderr.Text()), "\n"); line != "" {
					why += ": " + scratch.Text(line, dir)
				}
			}
			return why
		}
	}
	if r := runAt(have, gitRound, len(gitNamed)-1); r.Stdout == nil || r.Stdout.Text() != base+"\n"+head+"\n" {
		return "git rev-parse did not answer the two commits of the example, so the repository is not the example's"
	}
	return ""
}
