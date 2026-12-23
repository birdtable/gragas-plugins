package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

// GoVet provides plan, findings and preset. It has no entries or rank: the analyzers are code, so the preset is only
// which build runs and the flags it is given.
type GoVet struct{ plugin.Unsupported }

const (
	program = "go"
	modPath = "tools/go.mod"
	sumfile = "tools/go.sum"
)

// Plan is three rounds, all for a run:
//
//	0: read the project's tools/go.mod, tools/go.sum and placed go-analyzers.json
//	1: `go list` over ./..., the files go analyses, then `go tool -modfile=tools/go.mod -n <name>`, the path of the
//	   installed build, with the two files placed
//	2: `go vet -json -vettool=<that path> ./...` over the fixtures
//
// The build is the tool line go-analyzers.json names, by its whole path; with none named, the name is the last element
// of the one `tool` line of tools/go.mod. A go.mod with no line, without the named one, or with several and none named,
// is refused: the plugin runs one build and will not guess which.
func (GoVet) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if req.For == wire.ForConfig {
		// go vet has no config: the analyzers are code. The plan is one round with nothing to read, and a config
		// handed to it is refused at its data.
		for i := range req.Config {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/config/%d/data", i), "%s", "go vet has no config file; the analyzers are code, found by tools/go.mod")
		}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{}}, nil
	}
	if req.For != wire.ForRun {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin plans for config and run, not %s", req.For)
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to vet")
	}
	switch req.Round {
	case 0:
		return wire.PlanResponse{Steps: []wire.Step{{Read: &wire.Read{Glob: modPath}}, {Read: &wire.Read{Glob: sumfile}}, {Read: &wire.Read{Glob: placedAt}}}}, nil
	case 1:
		files, mod := modules(req.Have)
		if mod == "" {
			return wire.PlanResponse{}, plugin.Unreadablef("/body/have", "no %s in what was gathered", modPath)
		}
		for _, f := range files {
			if f.Path == sumfile {
				if err := checkSum(string(f.Data.Data)); err != nil {
					return wire.PlanResponse{}, plugin.Refusedf("/body/have", "%s", err)
				}
			}
		}
		set, err := readPlaced(req.Have)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		name, err := toolName(mod, set.Build)
		if err != nil {
			return wire.PlanResponse{}, plugin.Refusedf("/body/have", "%s", err)
		}
		// The list is asked with the vet's environment and level, so it names the files the vet of round 2 reads; the
		// tool line comes last, so the run before round 2 is the one that names the build.
		list := &wire.Run{Program: program, Level: wire.LevelIsolated, Place: files,
			Argv: []string{"list", "-json=Dir,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,SFiles", "./..."}}
		run := &wire.Run{Program: program, Level: wire.LevelIsolated, Place: files,
			Argv: []string{"tool", "-modfile=" + modPath, "-n", name}}
		return wire.PlanResponse{Steps: []wire.Step{{Run: list}, {Run: run}}}, nil
	case 2:
		files, _ := modules(req.Have)
		exe, why := installed(req.Have, req.Scratch)
		if why != "" {
			return wire.PlanResponse{}, plugin.Unreadablef("/body/have", "%s", why)
		}
		set, err := readPlaced(req.Have)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		argv := append([]string{"vet", "-json", "-vettool=" + exe}, set.words()...)
		run := &wire.Run{Program: program, Level: wire.LevelIsolated, Place: files, Argv: append(argv, "./...")}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 2", req.Round)
}

// modules is the files round 0 read, and tools/go.mod's text.
func modules(have []wire.Result) ([]wire.File, string) {
	files := []wire.File{}
	mod := ""
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			switch f.Path {
			case modPath:
				mod = string(f.Data.Data)
				files = append(files, f)
			case sumfile:
				files = append(files, f)
			}
		}
	}
	return files, mod
}

// toolName is what `go tool` is asked for: build, a tool line's whole path, or else the name it knows the one tool
// line of a go.mod by: the last element of its path, less a major
// version element (github.com/x/analyzers/v2/cmd/lint is lint; a path ending in /v2 is the element before it). The
// file is read by x/mod/modfile, as go reads it, so a quoted path, a block and a comment are what go makes of them.
func toolName(mod, build string) (string, error) {
	f, err := modfile.Parse(modPath, []byte(mod), nil)
	if err != nil {
		return "", fmt.Errorf("%s is not a go.mod: %s", modPath, firstLine(err.Error()))
	}
	if build != "" {
		// Both the file and the tool line are the project's text: no word that go would read as a flag reaches it.
		if err := module.CheckImportPath(build); err != nil {
			return "", fmt.Errorf("%s names a build that is not an import path: %q", placedAt, build)
		}
		for _, t := range f.Tool {
			if t.Path == build {
				return build, nil
			}
		}
		return "", fmt.Errorf("%s has no tool line %q, which %s names as the build", modPath, build, placedAt)
	}
	switch len(f.Tool) {
	case 0:
		return "", fmt.Errorf("%s has no tool line: `go get -tool` has not installed the analyzers", modPath)
	case 1:
		p := f.Tool[0].Path
		if err := module.CheckImportPath(p); err != nil {
			return "", fmt.Errorf("the tool line %q is not an import path: %s", p, firstLine(err.Error()))
		}
		name := path.Base(p)
		if isMajor(name) {
			name = path.Base(path.Dir(p))
		}
		if name == "" || name == "." || name == "/" {
			return "", fmt.Errorf("the tool line %q names no tool", p)
		}
		return name, nil
	}
	paths := make([]string, len(f.Tool))
	for i, t := range f.Tool {
		paths[i] = t.Path
	}
	return "", fmt.Errorf("%s has %d tool lines (%s): the plugin runs one build, so an entry's options name it", modPath, len(paths), strings.Join(paths, ", "))
}

// checkSum reads tools/go.sum as go does: each line is a module path, a version and an `h1:` hash, three fields, the
// version a valid one (with an optional /go.mod suffix). Any other shape is refused, naming the line.
func checkSum(sum string) error {
	for i, line := range strings.Split(sum, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		f := strings.Fields(line)
		if len(f) != 3 || !strings.HasPrefix(f[2], "h1:") {
			return fmt.Errorf("%s line %d is not `module version h1:hash`", sumfile, i+1)
		}
		if err := module.Check(f[0], strings.TrimSuffix(f[1], "/go.mod")); err != nil {
			return fmt.Errorf("%s line %d: %s", sumfile, i+1, firstLine(err.Error()))
		}
	}
	return nil
}

// installed is the path `go tool -n` printed, from the one run of round 1.
func installed(have []wire.Result, dir string) (string, string) {
	for i := len(have) - 1; i >= 0; i-- {
		r := have[i]
		if r.Kind != wire.KindRun {
			continue
		}
		if r.Exit == nil || *r.Exit != 0 || r.Stdout == nil {
			return "", "go tool -n did not print the installed build: " + scratch.Text(strings.TrimSpace(r.Stderr.Text()), dir)
		}
		out := strings.TrimSpace(r.Stdout.Text())
		if out == "" || strings.ContainsAny(out, "\r\n") {
			return "", "go tool -n printed no single path for the installed build"
		}
		return out, ""
	}
	return "", "no run of go tool -n in what was gathered"
}

// report is one analyzer's diagnostics, as `go vet -json` prints them: a package, then an analyzer, then a list.
type diag struct {
	Posn    string `json:"posn"`
	Message string `json:"message"`
}

// pkg is one package of `go list -json`, with the files of it that go vet reads.
type pkg struct {
	Dir          string
	GoFiles      []string
	CgoFiles     []string
	TestGoFiles  []string
	XTestGoFiles []string
	SFiles       []string
}

// unread is why the run does not stand for every .go and .s fixture: go list did not finish, or names none of a fixture,
// which a build line, the file's name (`_GOOS`, a leading `_` or `.`), a testdata folder or a nested module leaves
// out. go vet exits 0 over the files left, so the list is go's own answer and no build line is read here.
func unread(have []wire.Result, fixtures []string, dir string) (string, error) {
	var list *wire.Result
	for i := range have {
		if have[i].Kind == wire.KindRun && have[i].Round == 1 && have[i].Step == 0 {
			list = &have[i]
		}
	}
	if list == nil {
		return "", plugin.Unreadablef("/body/have", "no run of go list in what was gathered")
	}
	if list.Cut != nil && *list.Cut {
		return "go list's answer was cut short, so the files go vet read are not known", nil
	}
	if list.Exit == nil || *list.Exit != 0 || list.Stdout == nil {
		return "go list did not finish, so the files go vet read are not known: " + scratch.Text(firstLine(strings.TrimSpace(list.Stderr.Text())), dir), nil
	}
	analysed := map[string]bool{}
	outside := false
	dec := json.NewDecoder(strings.NewReader(list.Stdout.Text()))
	for dec.More() {
		var p pkg
		if err := dec.Decode(&p); err != nil {
			return "go list's answer is not JSON: " + err.Error(), nil
		}
		for _, files := range [][]string{p.GoFiles, p.CgoFiles, p.TestGoFiles, p.XTestGoFiles, p.SFiles} {
			for _, f := range files {
				at := cut(p.Dir+"/"+f, dir)
				analysed[at] = true
				outside = outside || at == p.Dir+"/"+f
			}
		}
	}
	for _, f := range fixtures {
		if ext := path.Ext(f); (ext == ".go" || ext == ".s") && !analysed[path.Clean(f)] {
			if outside {
				return "go list named a folder that is not under the scratch folder as the run named it (it may print the folder's resolved name), so " + f + " is not known to be analysed", nil
			}
			return "go vet did not analyse " + f + ": go leaves it out (a build line, its name, a testdata folder or a nested module)", nil
		}
	}
	return "", nil
}

// Findings reads the run's report: each diagnostic, keyed by its analyzer, an error at its line and column. A run that
// did not exit 0 with its report read did not run: go vet exits 0 with -json whatever it found, and 1 for a failure.
// Neither did one that left a .go or .s fixture unread.
func (GoVet) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	var run *wire.Result
	for i := len(req.Have) - 1; i >= 0 && run == nil; i-- {
		if req.Have[i].Kind == wire.KindRun {
			run = &req.Have[i]
		}
	}
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	no := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if run.Cut != nil && *run.Cut {
		return no("go vet's report was cut short, so it is not the whole run")
	}
	if run.Exit == nil || *run.Exit != 0 {
		return no("go vet did not finish: " + scratch.Text(firstLine(strings.TrimSpace(run.Stderr.Text())), req.Scratch))
	}
	why, err := unread(req.Have, req.Fixtures, req.Scratch)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	if why != "" {
		return no(why)
	}
	// go vet -json prints one `# <package>` line and one JSON object for each package, a bare {} for a package with
	// nothing to say. Which stream holds the objects depends on the go that runs and on the x/tools the analyzers were
	// built with: go 1.26 and later asks the tool for its stdout and passes it through, and before that the tool's
	// print arrives on stderr. So both are read, value by value, and a run with no object on either is no clean run.
	out := []wire.Finding{}
	reports := 0
	for _, stream := range []string{run.Stdout.Text(), run.Stderr.Text()} {
		dec := json.NewDecoder(strings.NewReader(stripComments(stream)))
		for {
			var pkg map[string]map[string]json.RawMessage
			// Read to the end: More stops at a closing bracket, which would leave the rest unread.
			if err := dec.Decode(&pkg); errors.Is(err, io.EOF) {
				break
			} else if err != nil {
				return no("go vet's report is not JSON: " + err.Error())
			}
			reports++
			for _, name := range sortedKeys(pkg) {
				for _, analyzer := range sortedKeys(pkg[name]) {
					var ds []diag
					if json.Unmarshal(pkg[name][analyzer], &ds) != nil {
						// An analyzer that failed prints {"error": "..."} and go vet still exits 0: that analyzer did not run.
						return no(fmt.Sprintf("the analyzer %s failed on %s: %s", analyzer, name, firstLine(string(pkg[name][analyzer]))))
					}
					for _, d := range ds {
						p, l, c := position(d.Posn, req.Scratch)
						out = append(out, wire.Finding{Key: analyzer, Message: d.Message, Path: p, Line: l, Column: c, Severity: wire.SeverityError})
					}
				}
			}
		}
	}
	if reports == 0 {
		return no("go vet printed no report on stdout or stderr, so what it found is not known")
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}
