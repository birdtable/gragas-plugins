package main

// The recorded calls of a plugin, each run once with no network block and once behind it, and the two
// answers compared. With the sandbox netblock gragas reads a JSON or YAML config with no block unless the
// manifest says that the config loads code. So each side installs a copy of the bundle: one that says it
// does not, for the run with no block, and one that says it does, for the run behind it. Each run must show
// on which side of the block it ran: a gragas document names the tools it ran without the block.

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/birdtable/go-files/confine"
)

// side is what one run of a call gave.
type side struct {
	Response  []byte // the case's response.json, none where the run failed
	Unblocked bool   // the run's document names the tool as run without the block
	Failed    string // why the run did not end done, "" where it did
	Took      time.Duration
}

// answer is what judge reads of a response.
type answer struct {
	OK *struct {
		Ran      *bool             `json:"ran"`
		Why      string            `json:"why"`
		Findings []json.RawMessage `json:"findings"`
	} `json:"ok"`
}

// judge is why a call is red, "" where the run behind the block answers as the run with none does.
func judge(op string, open, held side) string {
	if open.Failed != "" {
		return "does not run with no block either: " + open.Failed
	}
	if !open.Unblocked {
		if held.Failed != "" && !held.Unblocked {
			return "cannot answer behind the block: " + held.Failed
		}
		return "no run with no block: this one did not say it ran without it (a config that is code always runs behind it), so nothing is compared"
	}
	if held.Unblocked {
		return "the block was not reached: the run behind it says it ran without it"
	}
	if held.Failed != "" {
		return "cannot answer behind the block: " + held.Failed
	}
	var o, h answer
	var all [2]any
	for i, s := range []struct {
		data []byte
		into *answer
	}{{open.Response, &o}, {held.Response, &h}} {
		if err := errors.Join(json.Unmarshal(s.data, s.into), json.Unmarshal(s.data, &all[i])); err != nil {
			return "an answer is not JSON: " + err.Error()
		}
	}
	if op == "findings" {
		if o.OK == nil || o.OK.Ran == nil || !*o.OK.Ran || len(o.OK.Findings) == 0 {
			return nothingShown
		}
		if h.OK != nil && h.OK.Ran != nil && !*h.OK.Ran {
			return "cannot answer behind the block: " + h.OK.Why
		}
		if h.OK != nil && len(h.OK.Findings) < len(o.OK.Findings) {
			return fmt.Sprintf("fewer findings behind the block: %d of %d", len(h.OK.Findings), len(o.OK.Findings))
		}
	}
	if !reflect.DeepEqual(all[0], all[1]) {
		return "the answers differ"
	}
	return ""
}

// remove removes the file or folder at path, which may be gone already.
func remove(path string) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err == nil {
		err = errors.Join(confine.RemoveAll(root, filepath.Base(path)), root.Close())
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ranWithout reads, from what a gragas run with --json printed, whether its document names tool as run
// without the network block. An output with no document is an error, never a run behind the block.
func ranWithout(out []byte, tool string) (bool, error) {
	type document struct {
		Without []string `json:"ran_without_block"`
	}
	for at := 0; at < len(out); {
		if out[at] == '{' || out[at] == '[' {
			dec := json.NewDecoder(bytes.NewReader(out[at:]))
			var docs []document
			if out[at] == '{' {
				docs = make([]document, 1)
				if dec.Decode(&docs[0]) == nil {
					return slices.Contains(docs[0].Without, tool), nil
				}
			} else if dec.Decode(&docs) == nil {
				return slices.ContainsFunc(docs, func(d document) bool { return slices.Contains(d.Without, tool) }), nil
			}
		}
		next := bytes.IndexByte(out[at:], '\n')
		if next < 0 {
			break
		}
		at += next + 1
	}
	return false, errors.New("the run printed no JSON document")
}

// saying makes the manifest copy that says whether the tool's configs load code. One that says they do takes
// each read of one behind the block.
func saying(loads bool) func([]byte) ([]byte, error) {
	return func(manifest []byte) ([]byte, error) { return say(manifest, loads) }
}

func say(manifest []byte, loads bool) ([]byte, error) {
	var m map[string]any
	dec := json.NewDecoder(bytes.NewReader(manifest))
	dec.UseNumber()
	if err := dec.Decode(&m); err != nil {
		return nil, err
	}
	m["config_loads_code"] = loads
	return json.Marshal(m)
}

// probe is a call the comparison makes besides the recorded ones, with the files it lays at the project's
// root.
type probe struct {
	name     string
	call     call
	files    map[string]string
	recorded bool // one of record.json's calls, not one of the job's own
}

// probes are a plugin's own calls. golangci-lint's recorded calls load no Go code, so it lints a module
// that imports the standard library, and one that imports a package from the module cache too. The second
// takes the package by a replace line to the folder in the cache, since a lint run is given no go.sum.
func probes(root string, p plan) ([]probe, error) {
	// osv-scanner's recorded calls name no config here, so the block is never reached: this one does.
	switch p.Name {
	case "osv-scanner":
		return []probe{{"with a config", call{Op: "findings", Config: []string{"osv-scanner.toml"}, Fixtures: []string{"src/go.mod", "osv-db/osv-scalibr/Go/all.zip"}, Case: 901},
			map[string]string{"osv-scanner.toml": "[[IgnoredVulns]]\nid = \"GO-0000-0000\"\nreason = \"an ignore of no real advisory\"\n"}, false}}, nil
	case "go":
		// go has no record.json. One module that imports the standard library alone, with Go's own vet as the
		// project's build of analyzers.
		files := map[string]string{
			"go.mod":                               "module probe\n\ngo 1.24\n",
			"main.go":                              "package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Printf(\"%d\\n\", \"x\")\n}\n",
			"tools/go.mod":                         "module probe/tools\n\ngo 1.24\n\ntool cmd/vet\n",
			".gragas/presets/go/go-analyzers.json": "{\"on\": [\"printf\"], \"flags\": {}}\n",
		}
		return []probe{{"standard library", call{Op: "findings", Fixtures: []string{"go.mod", "main.go", "tools/go.mod", ".gragas/presets/go/go-analyzers.json"}, Case: 901}, files, false}}, nil
	}
	if p.Name != "golangci-lint" {
		return nil, nil
	}
	const dep = "go.yaml.in/yaml/v3"
	dir := filepath.Join(root, "plugins", p.Name)
	if _, err := run(dir, []string{"GOWORK=off"}, "go", "mod", "download", dep); err != nil {
		return nil, err
	}
	out, err := run(dir, []string{"GOWORK=off"}, "go", "list", "-m", "-f", "{{.Dir}}", dep)
	if err != nil {
		return nil, err
	}
	module := func(rest string) string { return "module probe\n\ngo 1.24\n" + rest }
	config := "version: \"2\"\n"
	lint := func(number int) call {
		return call{Op: "findings", Config: []string{".golangci.yml"}, Fixtures: []string{"go.mod", "main.go"}, Case: number}
	}
	return []probe{
		{"standard library", lint(901), map[string]string{
			".golangci.yml": config, "go.mod": module(""),
			"main.go": "package main\n\nimport \"os\"\n\nfunc main() {\n\tos.Remove(\"x\")\n}\n",
		}, false},
		{"module cache", lint(902), map[string]string{
			".golangci.yml": config,
			"go.mod":        module("\nrequire " + dep + " v3.0.0\n\nreplace " + dep + " => " + strconv.Quote(strings.TrimSpace(out)) + "\n"),
			"main.go":       "package main\n\nimport (\n\t\"os\"\n\n\t\"" + dep + "\"\n)\n\nfunc main() {\n\tvar v int\n\tyaml.Unmarshal(nil, &v)\n\tos.Remove(\"x\")\n}\n",
		}, false},
	}, nil
}

// goPlan is the plan of go, which has no record.json: no recorded call, and the runner's Go as its tool.
func goPlan() (plan, error) {
	version, _, err := execute("", nil, nil, false, "go", "env", "GOVERSION")
	return plan{Name: "go", Version: "5.0.1", Bundle: "plugins/go/5.0.1",
		Calls: calls{Tool: "go", Version: strings.TrimPrefix(strings.TrimSpace(string(version)), "go")}}, err
}

// notCompared writes the table of a plugin none of whose calls can be run, with why, so it is named beside
// the others.
func notCompared(out string, p plan, why error) error {
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}
	table := fmt.Sprintf("| %s %s | verdict |\n|---|---|\n| every call | not compared: %v |\n", p.Name, p.Version, why)
	fmt.Print(table)
	return os.WriteFile(filepath.Join(out, "behind.md"), []byte(table), 0o600)
}

// numbered gives each call with no case number one of its own, from 999 down, past those record.json names:
// gragas would take the next free one, and the answer is read from the case's folder.
func numbered(calls []call) []call {
	out := slices.Clone(calls)
	next := 999
	for i := range out {
		if out[i].Case != 0 {
			continue
		}
		for slices.ContainsFunc(calls, func(c call) bool { return c.Case == next }) {
			next--
		}
		out[i].Case = next
		next--
	}
	return out
}

// copyBundle copies the bundle's regular files to to, the manifest through change.
func copyBundle(from, to string, change func([]byte) ([]byte, error)) error {
	return filepath.WalkDir(from, func(name string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(from, name)
		if err != nil {
			return err
		}
		if _, err := copyFile(name, filepath.Join(to, rel)); err != nil || rel != "plugin.json" || change == nil {
			return err
		}
		data, err := os.ReadFile(name)
		if err != nil {
			return err
		}
		if data, err = change(data); err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(to, rel), data, 0o600)
	})
}

// behind runs the comparison of a plugin's calls and writes its table to out. It approves the plugin, so it
// runs on a GitHub-hosted runner alone. It ends in an error when any call is red.
func behind(dir, plugin, out string) error {
	if err := hosted(); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	p, err := plan{}, error(nil)
	if plugin == "go" {
		p, err = goPlan()
	} else {
		p, err = readPlan(root, plugin)
	}
	// A tool with no pin here is run from the file the workflow fetched and checked.
	given := os.Getenv("BEHIND_TOOL")
	if errors.Is(err, errNoPin) && given != "" {
		err = nil
	} else {
		given = ""
	}
	if errors.Is(err, errNoPin) {
		return errors.Join(err, notCompared(out, p, err))
	}
	if err != nil {
		return err
	}
	extra, err := probes(root, p)
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "plugin-behind-")
	if err != nil {
		return err
	}
	defer func() { _ = remove(tmp) }()
	if tmp, err = confine.Final(tmp); err != nil {
		return err
	}
	bin := filepath.Join(tmp, "bin")
	if err := os.Mkdir(bin, 0o700); err != nil {
		return err
	}
	tool := filepath.Join(bin, p.Calls.Tool)
	if plugin == "go" {
		// The runner's own Go, where it stands: a copy would not find its root.
		tool, err = exec.LookPath("go")
	} else if given == "" {
		tool, err = install(root, bin, p)
	} else if _, err = copyFile(given, tool); err == nil {
		err = os.Chmod(tool, 0o700)
	}
	if err != nil {
		return err
	}
	gragas, err := buildGragas(root, bin)
	if err != nil {
		return err
	}
	bundle := filepath.Join(root, filepath.FromSlash(p.Bundle))
	calls := []probe{}
	for _, c := range numbered(p.Calls.Calls) {
		calls = append(calls, probe{name: "recorded " + strconv.Itoa(c.Case), call: c, recorded: true})
	}
	calls = append(calls, extra...)

	got := make([][2]side, len(calls))
	var behindIt opener // the pass behind the block, for the calls the job runs with none
	for at, change := range []func([]byte) ([]byte, error){saying(false), saying(true)} {
		base := filepath.Join(tmp, strconv.Itoa(at))
		work, state := filepath.Join(base, "work"), filepath.Join(base, "state")
		installed := filepath.Join(base, "bundle", p.Name, p.Version)
		for _, d := range []string{work, state} {
			if err := os.MkdirAll(d, 0o700); err != nil {
				return err
			}
		}
		if err := copyBundle(bundle, installed, change); err != nil {
			return err
		}
		env, err := setUp(root, base, work, state, bundle, installed, p, tool, gragas)
		if err != nil {
			return err
		}
		// ast-grep's configs resolve from node_modules, which gragas asks to be there for a config that loads
		// code; its calls need nothing in it.
		if p.Name == "ast-grep" {
			if err := os.MkdirAll(filepath.Join(work, "node_modules"), 0o700); err != nil {
				return err
			}
		}
		if at == 1 {
			behindIt = opener{gragas: gragas, tool: tool, work: work, installed: installed, bundle: bundle, base: base, env: env, plan: p}
			if p.Pin.Npm {
				behindIt.node = filepath.Join(base, "node")
			}
		}
		for i, c := range calls {
			if got[i][at], err = runSide(work, env, gragas, bundle, installed, p, c); err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}
		}
	}

	built := filepath.Join(bin, "plugin-program")
	var unbuilt error
	if slices.ContainsFunc(got, needsTheJob) {
		_, unbuilt = run(root, nil, "go", "build", "-o", built, "./plugins/"+p.Name)
		behindIt.plugin = built
	}

	var table strings.Builder
	fmt.Fprintf(&table, "| %s %s: call | op | no block | behind the block | no-block side by | verdict |\n|---|---|---|---|---|---|\n", p.Name, p.Version)
	red := 0
	for i, c := range calls {
		cell := func(s side) string {
			var a answer
			text := s.Took.Round(time.Millisecond).String()
			if c.call.Op == "findings" && json.Unmarshal(s.Response, &a) == nil && a.OK != nil {
				text = fmt.Sprintf("%d findings, %s", len(a.OK.Findings), text)
			}
			return text
		}
		open, by := cell(got[i][0]), "gragas"
		var verdict string
		var isRed bool
		if needsTheJob(got[i]) {
			by = "the job"
			var diffs []string
			var took time.Duration
			var compared int
			err := unbuilt
			if err == nil {
				diffs, compared, took, err = behindIt.compare(c, i)
			}
			open = took.Round(time.Millisecond).String()
			verdict, isRed = judgeByTheJob(c, got[i][1], diffs, compared, err)
		} else {
			verdict, isRed = judgeByGragas(c, got[i][0], got[i][1])
		}
		if isRed {
			red++
		}
		fmt.Fprintf(&table, "| %s | %s | %s | %s | %s | %s |\n", c.name, c.call.Op, open, cell(got[i][1]), by,
			strings.ReplaceAll(strings.ReplaceAll(cmp.Or(verdict, "same"), "\n", " "), "|", `\|`))
	}
	for _, l := range leftOut[p.Name] {
		fmt.Fprintf(&table, "\nLeft out of the comparison in %s: %s.\n", l.stream, l.what)
	}
	fmt.Print(table.String())
	if err := os.MkdirAll(out, 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(out, "behind.md"), []byte(table.String()), 0o600); err != nil {
		return err
	}
	if red > 0 {
		return fmt.Errorf("%d of %d calls are red", red, len(calls))
	}
	return nil
}

// needsTheJob is true for a call that ran both times through gragas and both times behind the block, which
// the answer of the second run shows: the job is then its side with no block.
func needsTheJob(got [2]side) bool {
	open, held := got[0], got[1]
	return open.Failed == "" && !open.Unblocked && held.Failed == "" && !held.Unblocked
}

// judgeByTheJob is judge for a call whose side with no block was the job's own run of the steps. It says
// the verdict, "" where the sides are the same, and whether the row is red.
func judgeByTheJob(c probe, held side, diffs []string, compared int, err error) (string, bool) {
	op := c.call.Op
	if err != nil {
		return "not compared: " + err.Error(), true
	}
	if len(diffs) > 0 {
		return strings.Join(diffs, "; "), true
	}
	var h answer
	if op == "findings" {
		if err := json.Unmarshal(held.Response, &h); err != nil {
			return "an answer is not JSON: " + err.Error(), true
		}
		if h.OK != nil && h.OK.Ran != nil && !*h.OK.Ran && compared > 0 {
			return refusedBoth + ": " + h.OK.Why, !c.recorded
		}
	}
	// With no run step there is nothing the block could have changed.
	if compared == 0 {
		verdict := noTool
		if h.OK != nil && h.OK.Why != "" {
			verdict += ": " + h.OK.Why
		}
		return verdict, !c.recorded
	}
	if op == "findings" && (h.OK == nil || h.OK.Ran == nil || len(h.OK.Findings) == 0) {
		if c.recorded && h.OK != nil && h.OK.Ran != nil {
			return noFinding, false
		}
		return "no finding, so the run shows nothing", true
	}
	return "", false
}

// runSide runs one call in work and reads the answer it filed in the installed copy.
func runSide(work string, env []string, gragas, bundle, installed string, p plan, c probe) (side, error) {
	var s side
	answered := filepath.Join(installed, "testdata", "cases", strconv.Itoa(c.call.Case)+"-"+c.call.Op)
	// A released case of the same number must not be read as this run's answer.
	if err := remove(answered); err != nil {
		return s, err
	}
	err := withCall(work, bundle, p, c, func() (err error) {
		start := time.Now()
		printed, ran := run(work, env, gragas, append(recordArgs(installed, c.call), "--apply", "--json")...)
		s.Took = time.Since(start)
		without, unread := ranWithout([]byte(printed), p.Calls.Tool)
		s.Unblocked = without
		if ran == nil && unread != nil {
			return unread
		}
		if ran != nil {
			s.Failed = strings.TrimSpace(printed)
			return nil
		}
		s.Response, err = os.ReadFile(filepath.Join(answered, "response.json"))
		return err
	})
	return s, err
}

// withCall does do with a call's folder and its own files laid at the project's root.
func withCall(work, bundle string, p plan, c probe, do func() error) error {
	return inFolder(work, bundle, p, c.call, func() (err error) {
		for name, text := range c.files {
			file := filepath.Join(work, filepath.FromSlash(name))
			if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
				return err
			}
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				return err
			}
			defer func() { err = errors.Join(err, remove(file)) }()
		}
		return do()
	})
}

// noConfig is the verdict of a recorded call that names no config: nothing takes it behind the block.
const noConfig = "names no config, so it runs without the block: nothing is compared"

// noFinding is the verdict of a recorded call that showed no difference and has no finding.
const noFinding = "same, no finding on either side"

// judgeByGragas is judge for a call gragas ran on both sides: what it says, and whether the row is red.
func judgeByGragas(c probe, open, held side) (string, bool) {
	verdict := judge(c.call.Op, open, held)
	if c.recorded && open.Failed == "" && held.Failed == "" {
		if len(c.call.Config) == 0 && open.Unblocked && held.Unblocked {
			return noConfig, false
		}
		if verdict == nothingShown && sameWithNoFinding(open.Response, held.Response) {
			return noFinding, false
		}
	}
	return verdict, verdict != ""
}

// nothingShown is judge's verdict where the run with no block has no finding.
const nothingShown = "no finding with no block either, so the run shows nothing"

// sameWithNoFinding is true where both responses are one answer of a tool that ran and found nothing.
func sameWithNoFinding(a, b []byte) bool {
	var h answer
	var all [2]any
	if errors.Join(json.Unmarshal(a, &h), json.Unmarshal(a, &all[0]), json.Unmarshal(b, &all[1])) != nil {
		return false
	}
	return h.OK != nil && h.OK.Ran != nil && *h.OK.Ran && len(h.OK.Findings) == 0 && reflect.DeepEqual(all[0], all[1])
}
