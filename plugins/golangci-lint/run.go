package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// golangci-lint takes named files of one folder only, and only .go files. So a run over named files is one run a folder.
// A read holds three rounds of sixteen steps. The first step reads the named files (build.go), so the others are the most
// folders one read can lint.
const (
	roundSteps = 16
	readSteps  = 3*roundSteps - 1
)

// mostWhy bounds the tool's own error text in an answer, in runes.
const mostWhy = 1000

// unplaced follows the message of a finding whose path is no file of the project. The path is not said: one there can
// hold the machine's own folders.
const unplaced = " (golangci-lint placed this at a path that is no file of the project)"

// placed is the finding at its file of the project. A path that leaves the project, or is its root, is no file of it:
// the finding keeps the tool's message and loses its place, so it hides no other and the answer is one the host takes.
func placed(f wire.Finding) wire.Finding {
	if f.Path == "" {
		return f
	}
	p := path.Clean(strings.ReplaceAll(f.Path, `\`, "/"))
	if leaves(f) || p == "." {
		f.Path, f.Line, f.Column = "", 0, 0
		f.Message += unplaced
		return f
	}
	f.Path = p
	return f
}

// leaves is whether a finding's path is not below the project root. The tool on Windows can print either separator,
// and a path that starts at a drive is not below the root.
func leaves(f wire.Finding) bool {
	p := path.Clean(strings.ReplaceAll(f.Path, `\`, "/"))
	drive, _, ok := strings.Cut(p, ":")
	return ok && len(drive) == 1 || path.IsAbs(p) || p == ".." || strings.HasPrefix(p, "../")
}

// foldersOf groups the files by folder, in the order the folders are first named.
func foldersOf(files []string) [][]string {
	var out [][]string
	at := map[string]int{}
	for _, f := range files {
		d := path.Dir(f)
		i, ok := at[d]
		if !ok {
			i, out = len(out), append(out, nil)
			at[d] = i
		}
		out[i] = append(out[i], f)
	}
	return out
}

// isGoMod is whether the file is a module's go.mod, which a linter reads where the tool lints the folder.
func isGoMod(f string) bool { return path.Base(f) == "go.mod" }

// loneGoMod is whether a go.mod at the root is named with no .go file of its module, which leaves nothing to lint. A
// file below another named go.mod is that module's.
func loneGoMod(files []string) bool {
	ofAnother := func(f string) bool {
		return slices.ContainsFunc(files, func(m string) bool { return m != rootMod && isGoMod(m) && strings.HasPrefix(f, path.Dir(m)+"/") })
	}
	return slices.Contains(files, rootMod) && !slices.ContainsFunc(files, func(f string) bool { return !isGoMod(f) && !ofAnother(f) })
}

// notGo is the first of the files that is neither a .go file nor a go.mod, or "".
func notGo(files []string) string {
	if i := slices.IndexFunc(files, func(f string) bool { return path.Ext(f) != ".go" && !isGoMod(f) }); i >= 0 {
		return files[i]
	}
	return ""
}

// judgeRunConfigs holds each config a run gives the tool to the read's refusals and to the run's own, before any step.
// A config with no bytes is not judged, so it is not passed on.
func judgeRunConfigs(g wire.Gathered) error {
	for i, c := range g.Config {
		data, ok := configData(g, c)
		if !ok {
			return plugin.Refusedf(fmt.Sprintf("/config/%d", i), "the bytes of %s were not given, so a run cannot check it", c.Path)
		}
		f, why := settingsOf(c.Path, data)
		if why == "" {
			// settingsOf has read the same bytes, so this does not fail.
			if root, err := document(data); err != nil {
				why = err.Error()
			} else {
				// The built file counts its paths from the repository's root, which is the run's root.
				if mode := builtPaths(root); mode != nil {
					mode.Value = pathMode
				}
				why = runOnly(root, f)
			}
		}
		if why == "" {
			continue
		}
		at := fmt.Sprintf("/config/%d", i)
		if mappingFormat(path.Ext(c.Path)) {
			at += "/data"
		}
		return plugin.Refusedf(at, "%s", why)
	}
	return nil
}

// builtPaths is the path mode of a config that has the built file's, or nil.
func builtPaths(root *yaml.Node) *yaml.Node {
	if n := valueAt(root, []string{"run", "relative-path-mode"}); n != nil && n.Tag == "!!str" && n.Value == builtPathMode {
		return n
	}
	return nil
}

// pathModeIn is the path mode's node of a config whose path mode is one of modes, or nil.
func pathModeIn(root *yaml.Node, modes []string) *yaml.Node {
	if n := valueAt(root, []string{"run", "relative-path-mode"}); n != nil && n.Tag == "!!str" && slices.Contains(modes, n.Value) {
		return n
	}
	return nil
}

// fixtureConfig is the copy of the built file a fixture run is given.
const fixtureConfig = "golangci.fixture.yml"

// copyName is the name of the nth copy a folder's steps place. A step places a file only where none is, and the steps of
// a read share one scratch folder, so no two copies of a plan have one name.
func copyName(folder, n int) string {
	if folder == 0 && n == 0 {
		return fixtureConfig
	}
	return fmt.Sprintf("golangci.fixture-%d-%d.yml", folder, n)
}

// indented is a config someone may have written by hand, as indented JSON, which is YAML too: each scalar is decoded,
// so `True` and a key with no value are written as JSON has them.
func indented(root *yaml.Node) ([]byte, error) {
	var b, out bytes.Buffer
	if err := writeNode(&b, root); err != nil {
		return nil, err
	}
	if err := json.Indent(&out, b.Bytes(), "", "  "); err != nil {
		return nil, err
	}
	out.WriteByte('\n')
	return out.Bytes(), nil
}

// countFromHere gives each run that loads a config whose path mode is one of modes a copy of it with the run's own.
// folder is the steps' place among the plan's folders, over all its rounds.
func countFromHere(steps []wire.Step, folder int, g wire.Gathered, modes ...string) error {
	n := 0
	for _, c := range g.Config {
		data, ok := configData(g, c)
		if !ok {
			continue
		}
		root, err := document(data)
		if err != nil {
			continue
		}
		mode := pathModeIn(root, modes)
		if mode == nil {
			continue
		}
		// Set where the tool reads it, so no second key is added under another spelling.
		mode.Value = pathMode
		text, err := indented(root)
		if err != nil {
			return err
		}
		for _, s := range steps {
			if i := slices.Index(s.Run.Argv, "{scratch}/"+c.Path); i >= 0 {
				name := copyName(folder, n)
				n++
				s.Run.Argv[i] = "{scratch}/" + name
				s.Run.Place = append(s.Run.Place, wire.File{Path: name, Data: wire.Bytes{Data: text}})
			}
		}
	}
	return nil
}

// planRun plans a run over named files: a step a folder, sixteen a round, each the declarative plan of that folder's
// files. The tool takes no go.mod by name: below the root a folder with a named one is linted as a folder, since from
// another module's folder that fails, where the .go files by name would pass with the go.mod unread. Any other file that is
// not .go plans nothing, and the findings say the tool did not run. A config with the built file's
// path mode is run as a copy of it that counts from the working folder.
func (p *plug) planRun(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := judgeRunConfigs(req.Gathered); err != nil {
		return wire.PlanResponse{}, err
	}
	if len(req.Fixtures) == 0 {
		return p.Plugin.Plan(req)
	}
	req.Fixtures = ownFiles(req.Fixtures)
	none := wire.PlanResponse{Steps: []wire.Step{}, Final: true}
	// No files left is no run: the declarative plan of none is the whole project's.
	if len(req.Fixtures) == 0 || notGo(req.Fixtures) != "" || loneGoMod(req.Fixtures) {
		return none, nil
	}
	// The tool reads the root go.mod from any package of its module, so with no .go file beside it, it has no run of its
	// own.
	folders := slices.DeleteFunc(foldersOf(req.Fixtures), func(f []string) bool { return slices.Equal(f, []string{rootMod}) })
	if len(folders) > readSteps {
		return wire.PlanResponse{}, plugin.Refusedf("/fixtures", "%d folders, and one read lints at most %d, a run each", len(folders), readSteps)
	}
	// Round 0 holds the read and fifteen folders.
	from := max(req.Round*roundSteps-1, 0)
	if from >= len(folders) {
		return wire.PlanResponse{}, plugin.Unsupportedf("round %d was asked, and %d folders end before it", req.Round, len(folders))
	}
	to := min((req.Round+1)*roundSteps-1, len(folders))
	out := wire.PlanResponse{Steps: []wire.Step{}, Final: to == len(folders)}
	if req.Round == 0 {
		out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: namedGlob}})
	}
	for i, files := range folders[from:to] {
		one := req
		one.Round, one.Fixtures = 0, files
		if slices.ContainsFunc(files, isGoMod) {
			// Below the root the folder is named, so that another module's folder fails the run. The host takes no
			// "." for a path, and at the root the .go files by name read the go.mod of the module they stand in.
			if dir := path.Dir(files[0]); dir != "." {
				one.Fixtures = []string{dir}
			} else {
				one.Fixtures = slices.DeleteFunc(slices.Clone(files), isGoMod)
			}
		}
		r, err := p.Plugin.Plan(one)
		if err != nil {
			return wire.PlanResponse{}, err
		}
		// No config: the declarative plan has no step, for this folder and every other.
		if len(r.Steps) == 0 {
			return none, nil
		}
		if err := countFromHere(r.Steps, from+i, req.Gathered, builtPathMode); err != nil {
			return wire.PlanResponse{}, err
		}
		out.Steps = append(out.Steps, r.Steps...)
	}
	return out, nil
}

// Findings reads every run of the plan. The answer holds one ran for all of them, so one folder the tool did not lint
// makes the whole answer "did not run": a failed run, with the tool's own error text, and, where files were named, a
// folder with type errors alone, since the tool runs no other linter over code it cannot type-check.
func (p *plug) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	if len(req.Fixtures) > 0 {
		if req.Fixtures = ownFiles(req.Fixtures); len(req.Fixtures) == 0 {
			return didNotRun(allTestdata), nil
		}
	}
	if f := notGo(req.Fixtures); f != "" {
		return didNotRun(fmt.Sprintf("%s: not a .go file, so golangci-lint cannot lint it by name", f)), nil
	}
	if loneGoMod(req.Fixtures) {
		return didNotRun("go.mod: golangci-lint reads it only with a .go file of its module"), nil
	}
	// Before the runs: a folder whose files the build leaves out fails in the tool's words, which name no file.
	leftOut, missing := unread(req)
	if leftOut != "" && slices.ContainsFunc(req.Have, func(r wire.Result) bool { return r.Kind == wire.KindRun }) {
		return didNotRun(leftOut), nil
	}
	out := wire.FindingsResponse{Ran: true, Findings: []wire.Finding{}}
	runs := 0
	for i, res := range req.Have {
		if res.Kind != wire.KindRun {
			continue
		}
		runs++
		one := req
		one.Have = req.Have[:i+1]
		r, err := p.Plugin.Findings(one)
		if err != nil {
			return wire.FindingsResponse{}, err
		}
		if !r.Ran {
			if text := errorText(res.Stderr.Text()); text != "" && res.Exit != nil && *res.Exit > 1 {
				r.Why = fmt.Sprintf("exit %d: %s", *res.Exit, text)
			}
			return r, nil
		}
		// Before any answer that names a finding's path.
		for i, f := range r.Findings {
			r.Findings[i] = placed(f)
		}
		if why, ok := unloaded(r.Findings); ok {
			return didNotRun(why), nil
		}
		if len(req.Fixtures) > 0 && len(r.Findings) > 0 && !slices.ContainsFunc(r.Findings, func(f wire.Finding) bool { return f.Key != "typecheck" }) {
			f := r.Findings[0]
			why := "typecheck: " + f.Message
			if f.Path != "" {
				why += " (" + f.Path + ")"
			}
			return didNotRun(why), nil
		}
		out.Findings = append(out.Findings, r.Findings...)
	}
	if runs == 0 {
		return p.Plugin.Findings(req)
	}
	// An answer is clean only where every named file's build lines were read.
	if missing != "" {
		return didNotRun(missing), nil
	}
	return out, nil
}

func didNotRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

// couldNotImport starts the message of a typecheck finding for an import the tool could not load.
const couldNotImport = "could not import "

// unloaded names the import the tool could not load, and the file that has it, where one of the findings says so. The
// tool then reports nothing of the other packages, so no run that holds one is an answer.
func unloaded(findings []wire.Finding) (string, bool) {
	for _, f := range findings {
		rest, ok := strings.CutPrefix(f.Message, couldNotImport)
		if f.Key != "typecheck" || !ok {
			continue
		}
		name, _, _ := strings.Cut(rest, " ")
		why := "typecheck: " + couldNotImport + name
		if f.Path != "" {
			why += " (" + f.Path + ")"
		}
		return why, true
	}
	return "", false
}

// errorText is what the tool said of its failure: its stderr without the warnings and the log's own framing, the cause
// first, since a reader may keep the start alone.
func errorText(stderr string) string {
	var lines []string
	for l := range strings.Lines(stderr) {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "level=warning") {
			continue
		}
		if msg, ok := strings.CutPrefix(l, `level=error msg="`); ok {
			l = strings.TrimSuffix(msg, `"`)
		}
		l = strings.TrimPrefix(strings.TrimPrefix(l, "Running error: "), "Error: ")
		if !slices.ContainsFunc(lines, func(had string) bool { return strings.HasSuffix(l, had) }) {
			lines = append(lines, l)
		}
	}
	text := strings.Join(lines, "; ")
	if runes := []rune(text); len(runes) > mostWhy {
		return wholeWords(string(runes[:mostWhy+1]))
	}
	return text
}

// wholeWords is a cut text without its last word, which the cut may have broken: the engine hides a login by its shape,
// and no longer knows half of one. A text with no white space is dropped.
func wholeWords(cut string) string {
	return strings.TrimRight(cut[:max(strings.LastIndexFunc(cut, unicode.IsSpace), 0)], " ;\n\t")
}
