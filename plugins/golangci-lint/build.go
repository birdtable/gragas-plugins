package main

import (
	"cmp"
	"fmt"
	"go/build/constraint"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// golangci-lint does not read a file whose build line or name leaves it out of the build, and prints nothing for it. So
// the run reads the named files back and holds each to the build it can tell from the file and the config. The system of
// the run is not known here (the request names none, and the plugin is wasm), so whatever turns on it is not decided.

// namedGlob reads the .go files the scratch folder holds, which are the named ones. One read holds 256 files.
const namedGlob = "**/*.go"

// truth is what a tag or a build line is, as far as the plugin can tell.
type truth int

const (
	no truth = iota
	unknown
	yes
)

var (
	systems = strings.Fields("aix android darwin dragonfly freebsd hurd illumos ios js linux netbsd openbsd plan9 solaris wasip1 windows zos")
	arches  = strings.Fields("386 amd64 arm arm64 loong64 mips mipsle mips64 mips64le ppc64 ppc64le riscv64 s390x wasm")
)

// build is what the config says of the build: the tags it sets, and whether test files are linted.
type build struct {
	tags  []string
	tests bool
}

// buildOf reads run.build-tags and run.tests of the config the run is given, keys folded as the tool folds them.
func buildOf(g wire.Gathered) (build, error) {
	b := build{tests: true}
	if len(g.Config) == 0 {
		return b, nil
	}
	data, ok := configData(g, g.Config[0])
	if !ok {
		return b, fmt.Errorf("the file %s was not given", g.Config[0].Path)
	}
	root, err := document(data)
	if err != nil {
		return b, err
	}
	tree := map[string]any{}
	if err := readInto(tree, root); err != nil {
		return b, err
	}
	run, _ := tree["run"].(map[string]any)
	if v, set := run["tests"].(bool); set {
		b.tests = v
	}
	switch v := run["build-tags"].(type) {
	case string:
		b.tags = strings.Split(v, ",")
	case []any:
		for _, t := range v {
			if s, ok := t.(string); ok {
				b.tags = append(b.tags, s)
			}
		}
	}
	return b, nil
}

func (b build) tag(name string) truth {
	switch {
	case slices.Contains(b.tags, name), name == "gc":
		return yes
	case slices.Contains(systems, name), slices.Contains(arches, name), name == "unix", name == "cgo",
		name == "boringcrypto", strings.HasPrefix(name, "go1."), strings.HasPrefix(name, "goexperiment."):
		return unknown
	}
	// An architecture's feature, such as amd64.v3.
	if arch, _, found := strings.Cut(name, "."); found && slices.Contains(arches, arch) {
		return unknown
	}
	return no
}

func (b build) eval(e constraint.Expr) truth {
	switch x := e.(type) {
	case *constraint.TagExpr:
		return b.tag(x.Tag)
	case *constraint.NotExpr:
		return yes - b.eval(x.X)
	case *constraint.AndExpr:
		return min(b.eval(x.X), b.eval(x.Y))
	case *constraint.OrExpr:
		return max(b.eval(x.X), b.eval(x.Y))
	}
	return unknown
}

// nameTags are the tags a file's name asks for, as go/build reads it: _GOOS, _GOARCH or _GOOS_GOARCH after the first
// underscore, before the extension, with or without _test.
func nameTags(file string) []string {
	name, _, _ := strings.Cut(path.Base(file), ".")
	_, rest, found := strings.Cut(name, "_")
	if !found {
		return nil
	}
	parts := strings.Split(rest, "_")
	if parts[len(parts)-1] == "test" {
		parts = parts[:len(parts)-1]
	}
	n := len(parts)
	switch {
	case n >= 2 && slices.Contains(systems, parts[n-2]) && slices.Contains(arches, parts[n-1]):
		return parts[n-2:]
	case n >= 1 && (slices.Contains(systems, parts[n-1]) || slices.Contains(arches, parts[n-1])):
		return parts[n-1:]
	}
	return nil
}

// buildLines are the build lines above the first line that is code: the //go:build lines, or, with none, the old
// // +build lines.
func buildLines(text string) []string {
	var goBuild, plusBuild []string
	inBlock := false
	for line := range strings.Lines(strings.TrimPrefix(text, "\ufeff")) {
		line = strings.TrimSpace(line)
		if inBlock {
			_, after, closed := strings.Cut(line, "*/")
			if !closed {
				continue
			}
			inBlock, line = false, strings.TrimSpace(after)
		}
		for strings.HasPrefix(line, "/*") {
			_, after, closed := strings.Cut(line[2:], "*/")
			inBlock, line = !closed, strings.TrimSpace(after)
		}
		switch {
		case line == "":
		case constraint.IsGoBuild(line):
			goBuild = append(goBuild, line)
		case constraint.IsPlusBuild(line):
			plusBuild = append(plusBuild, line)
		case !strings.HasPrefix(line, "//"):
			return orElse(goBuild, plusBuild)
		}
	}
	return orElse(goBuild, plusBuild)
}

func orElse(first, second []string) []string {
	if len(first) > 0 {
		return first
	}
	return second
}

// leftOut is why the tool may not have read the file, "" when its name and build lines put it in the build.
func (b build) leftOut(file, text string) string {
	if !b.tests && strings.HasSuffix(file, "_test.go") {
		return "a test file, and the config sets run.tests false"
	}
	for _, t := range nameTags(file) {
		if b.tag(t) != yes {
			return "its name builds it for " + t + " alone, and the run's system is not known"
		}
	}
	for _, line := range buildLines(text) {
		e, err := constraint.Parse(line)
		if err != nil {
			return "its build line does not parse: " + line
		}
		if b.eval(e) != yes {
			return "the build may leave it out: " + line
		}
	}
	return ""
}

// unread names the first of the named files the tool may not have read, with why: out is a file its own bytes or name
// put in doubt, missing a file whose bytes were not given. Both are "" for none.
func unread(req wire.FindingsRequest) (out, missing string) {
	if len(req.Fixtures) == 0 {
		return "", ""
	}
	b, err := buildOf(req.Gathered)
	if err != nil {
		return req.Fixtures[0] + ": the config's build tags are not read: " + err.Error(), ""
	}
	texts := map[string]string{}
	for _, r := range req.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			texts[f.Path] = string(f.Data.Raw())
		}
	}
	for _, f := range req.Fixtures {
		text, ok := texts[f]
		if !ok {
			missing = cmp.Or(missing, f+": its build lines were not read")
			continue
		}
		if why := b.leftOut(f, text); why != "" {
			return f + ": " + why, missing
		}
	}
	return "", missing
}
