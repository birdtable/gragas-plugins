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
			return "no finding with no block either, so the run shows nothing"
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

// against is the side the run behind the block is judged against, and whether it is the released recording.
// gragas runs some tools behind the block whatever their manifest says (one that loads code, or has its
// dependency folder linked in), so such a call has no run with no block: the case's released recording stands
// for it. A run that failed, and a call with no released recording, stay as they are.
func against(open side, released []byte) (side, bool) {
	if open.Unblocked || open.Failed != "" || released == nil {
		return open, false
	}
	return side{Response: released, Unblocked: true}, true
}

// releasedAnswer is the response.json the bundle holds for the call, nil where it holds none.
func releasedAnswer(bundle string, c call) ([]byte, error) {
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", strconv.Itoa(c.Case)+"-"+c.Op, "response.json"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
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
	name  string
	call  call
	files map[string]string
}

// probes are a plugin's own calls. golangci-lint's recorded calls load no Go code, so it lints a module
// that imports the standard library, and one that imports a package from the module cache too. The second
// takes the package by a replace line to the folder in the cache, since a lint run is given no go.sum.
func probes(root string, p plan) ([]probe, error) {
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
		}},
		{"module cache", lint(902), map[string]string{
			".golangci.yml": config,
			"go.mod":        module("\nrequire " + dep + " v3.0.0\n\nreplace " + dep + " => " + strconv.Quote(strings.TrimSpace(out)) + "\n"),
			"main.go":       "package main\n\nimport (\n\t\"os\"\n\n\t\"" + dep + "\"\n)\n\nfunc main() {\n\tvar v int\n\tyaml.Unmarshal(nil, &v)\n\tos.Remove(\"x\")\n}\n",
		}},
	}, nil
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
	p, err := readPlan(root, plugin)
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
	tool, err := install(root, bin, p)
	if err != nil {
		return err
	}
	gragas, err := buildGragas(root, bin)
	if err != nil {
		return err
	}
	bundle := filepath.Join(root, filepath.FromSlash(p.Bundle))
	calls := []probe{}
	for _, c := range p.Calls.Calls {
		calls = append(calls, probe{name: "recorded " + strconv.Itoa(c.Case), call: c})
	}
	calls = append(calls, extra...)

	got := make([][2]side, len(calls))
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
		for i, c := range calls {
			if got[i][at], err = runSide(work, env, gragas, bundle, installed, p, c); err != nil {
				return fmt.Errorf("%s: %w", c.name, err)
			}
		}
	}

	var table strings.Builder
	fmt.Fprintf(&table, "| %s %s: call | op | no block | behind the block | verdict |\n|---|---|---|---|---|\n", p.Name, p.Version)
	red := 0
	for i, c := range calls {
		released, err := releasedAnswer(bundle, c.call)
		if err != nil {
			return err
		}
		open, recording := against(got[i][0], released)
		verdict := judge(c.call.Op, open, got[i][1])
		if verdict != "" {
			red++
		}
		same := "same"
		if recording {
			same = "same as the released recording"
			if verdict != "" {
				verdict = "against the released recording: " + verdict
			}
		}
		cell := func(s side) string {
			var a answer
			text := s.Took.Round(time.Millisecond).String()
			if c.call.Op == "findings" && json.Unmarshal(s.Response, &a) == nil && a.OK != nil {
				text = fmt.Sprintf("%d findings, %s", len(a.OK.Findings), text)
			}
			return text
		}
		fmt.Fprintf(&table, "| %s | %s | %s | %s | %s |\n", c.name, c.call.Op, cell(open), cell(got[i][1]),
			strings.ReplaceAll(strings.ReplaceAll(cmp.Or(verdict, same), "\n", " "), "|", `\|`))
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

// runSide runs one call in work and reads the answer it filed in the installed copy.
func runSide(work string, env []string, gragas, bundle, installed string, p plan, c probe) (side, error) {
	var s side
	answered := filepath.Join(installed, "testdata", "cases", strconv.Itoa(c.call.Case)+"-"+c.call.Op)
	// A released case of the same number must not be read as this run's answer.
	if err := remove(answered); err != nil {
		return s, err
	}
	err := inFolder(work, bundle, p, c.call, func() (err error) {
		for name, text := range c.files {
			file := filepath.Join(work, name)
			if err := os.WriteFile(file, []byte(text), 0o600); err != nil {
				return err
			}
			defer func() { err = errors.Join(err, remove(file)) }()
		}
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
