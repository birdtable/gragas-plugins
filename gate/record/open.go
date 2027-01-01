package main

// The side with no block for a call gragas cannot run without it, such as one whose config is code. The job
// is that side: it asks the plugin's own program for its plan, round by round, as `plugin record` does, runs
// each run step as answered in a folder of its own, and compares what the tool gave with what the run behind
// the block filed for the same round and step.

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/birdtable/go-files/confine"
)

// inTheFolder stands in a filed request for the folder the run had.
const inTheFolder = "/scratch"

// blob is the contract's bytes: text where they are UTF-8, else base64.
type blob []byte

func (b blob) MarshalJSON() ([]byte, error) {
	if utf8.Valid(b) {
		return json.Marshal(map[string]string{"text": string(b)})
	}
	return json.Marshal(map[string]string{"base64": base64.StdEncoding.EncodeToString(b)})
}

func (b *blob) UnmarshalJSON(in []byte) error {
	var v struct {
		Text   *string `json:"text"`
		Base64 []byte  `json:"base64"`
	}
	if err := json.Unmarshal(in, &v); err != nil {
		return err
	}
	*b = v.Base64
	if v.Text != nil {
		*b = blob(*v.Text)
	}
	return nil
}

type file struct {
	Path string `json:"path"`
	Data blob   `json:"data"`
}

// result is one step's entry in a request's have.
type result struct {
	Round   int             `json:"round"`
	Step    int             `json:"step"`
	Kind    string          `json:"kind"`
	Exit    *int            `json:"exit,omitempty"`
	Stdout  *blob           `json:"stdout,omitempty"`
	Stderr  *blob           `json:"stderr,omitempty"`
	Cut     *bool           `json:"cut,omitempty"`
	Files   []file          `json:"files"`
	Paths   []string        `json:"paths,omitempty"`
	LeftOut json.RawMessage `json:"left_out,omitempty"`
}

// planned is what plan answers, and a step of it.
type planned struct {
	Steps []step `json:"steps"`
	Final bool   `json:"final"`
}

type step struct {
	Kind    string   `json:"kind"`
	Program string   `json:"program"`
	Argv    []string `json:"argv"`
	Stdin   *blob    `json:"stdin"`
	Place   []file   `json:"place"`
	Collect []string `json:"collect"`
}

// moved is r with each from in what the tool gave written as to.
func moved(r result, from, to string) result {
	swap := func(b []byte) blob { return bytes.ReplaceAll(b, []byte(from), []byte(to)) }
	for _, p := range []**blob{&r.Stdout, &r.Stderr} {
		if *p != nil {
			v := swap(**p)
			*p = &v
		}
	}
	r.Files = slices.Clone(r.Files)
	for i := range r.Files {
		r.Files[i].Data = swap(r.Files[i].Data)
	}
	r.Paths = slices.Clone(r.Paths)
	for i := range r.Paths {
		r.Paths[i] = strings.ReplaceAll(r.Paths[i], from, to)
	}
	return r
}

// unlike says where what the job's run of a step gave is not what the filed one gave, one entry for each part.
func unlike(open, held result) []string {
	var out []string
	code := func(p *int) string {
		if p == nil {
			return "none"
		}
		return fmt.Sprint(*p)
	}
	if code(open.Exit) != code(held.Exit) {
		out = append(out, fmt.Sprintf("exit %s with no block, %s behind it", code(open.Exit), code(held.Exit)))
	}
	text := func(name string, a, b []byte) {
		if bytes.Equal(a, b) {
			return
		}
		at := 0
		for at < min(len(a), len(b)) && a[at] == b[at] {
			at++
		}
		near := func(s []byte) string { return fmt.Sprintf("%q", s[max(0, at-40):min(len(s), at+80)]) }
		out = append(out, fmt.Sprintf("%s differs at byte %d (%d with no block, %d behind it): %s against %s",
			name, at, len(a), len(b), near(a), near(b)))
	}
	bytesOf := func(p *blob) []byte {
		if p == nil {
			return nil
		}
		return *p
	}
	if held.Cut != nil && *held.Cut {
		out = append(out, "the filed output is cut, so it is not compared")
	} else {
		text("stdout", bytesOf(open.Stdout), bytesOf(held.Stdout))
		text("stderr", bytesOf(open.Stderr), bytesOf(held.Stderr))
	}
	files := func(r result) map[string]blob {
		m := map[string]blob{}
		for _, f := range r.Files {
			m[f.Path] = f.Data
		}
		return m
	}
	a, b := files(open), files(held)
	names := slices.Collect(maps.Keys(a))
	for name := range b {
		if _, ok := a[name]; !ok {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	for _, name := range names {
		_, inOpen := a[name]
		_, inHeld := b[name]
		if inOpen != inHeld {
			out = append(out, fmt.Sprintf("the file %s is there with no block: %t, behind it: %t", name, inOpen, inHeld))
			continue
		}
		text("file "+name, a[name], b[name])
	}
	return out
}

// replay asks for the plan round by round until it is final, with the filed results of the rounds before as
// what is held, runs each run step, and says where that is not what was filed. A read step runs nothing.
func replay(filed []result, ask func(round int, have []result) (planned, error), do func(s step) (result, error)) ([]string, int, error) {
	var out []string
	asked := map[[2]int]bool{}
	compared := 0
	for round := 0; ; round++ {
		if round == 16 {
			return nil, 0, errors.New("the plan is not final after 16 rounds")
		}
		have := []result{}
		for _, r := range filed {
			if r.Round < round {
				have = append(have, r)
			}
		}
		next, err := ask(round, have)
		if err != nil {
			return nil, 0, err
		}
		for i, s := range next.Steps {
			asked[[2]int{round, i}] = true
			at := slices.IndexFunc(filed, func(r result) bool { return r.Round == round && r.Step == i })
			if at < 0 || filed[at].Kind != s.Kind {
				return append(out, fmt.Sprintf("round %d step %d: the plan asks for a %s step that was not filed behind the block", round, i, s.Kind)), compared, nil
			}
			if s.Kind != "run" {
				continue
			}
			compared++
			got, err := do(s)
			if err != nil {
				return nil, 0, fmt.Errorf("round %d step %d: %w", round, i, err)
			}
			for _, d := range unlike(got, filed[at]) {
				out = append(out, fmt.Sprintf("round %d step %d: %s", round, i, d))
			}
		}
		if next.Final {
			break
		}
	}
	for _, r := range filed {
		if !asked[[2]int{r.Round, r.Step}] {
			out = append(out, fmt.Sprintf("round %d step %d: filed behind the block, and the plan here does not ask for it", r.Round, r.Step))
		}
	}
	return out, compared, nil
}

// printedOtherwise holds round 0 of the job's plan to what `plugin record` prints without --apply: "" where
// they are the same run steps.
func printedOtherwise(preview string, first planned) string {
	var printed, wanted []string
	for line := range strings.SplitSeq(preview, "\n") {
		if at := strings.Index(line, "round 0, step "); at >= 0 && strings.Contains(line, " runs ") {
			printed = append(printed, strings.TrimSpace(line[at:]))
		}
	}
	for i, s := range first.Steps {
		if s.Kind == "run" {
			wanted = append(wanted, strings.TrimSpace(fmt.Sprintf("round 0, step %d runs %s %s", i, s.Program, strings.Join(s.Argv, " "))))
		}
	}
	if slices.Equal(printed, wanted) {
		return ""
	}
	return fmt.Sprintf("round 0 is not what plugin record prints: the job got %q, it prints %q", wanted, printed)
}

// opener is what the job needs to be the side with no block.
type opener struct {
	gragas, plugin  string // gragas, and the plugin's own program
	tool            string // the tool's program
	work, installed string // the run behind the block: its project and its bundle copy
	bundle, base    string
	env             []string // of the run behind the block
	node            string   // the folder of the job's copy of node, "" where the tool needs none
	plan            plan
}

// manifestOf is what the job reads of a plugin.json.
type manifestOf struct {
	Targets     []string `json:"targets"`
	ResolveFrom *string  `json:"resolve_from"`
}

// compare runs one call with no block and says where it is unlike the run behind it, "" where it is the same.
func (o opener) compare(c probe, at int) (diffs []string, compared int, took time.Duration, err error) {
	b, err := os.ReadFile(filepath.Join(o.installed, "testdata", "cases", strconv.Itoa(c.call.Case)+"-"+c.call.Op, "request.json"))
	if err != nil {
		return nil, 0, 0, err
	}
	var filed struct {
		Contract json.RawMessage `json:"contract"`
		Features json.RawMessage `json:"features"`
		Body     struct {
			ToolVersion string   `json:"tool_version"`
			Have        []result `json:"have"`
		} `json:"body"`
	}
	if err := json.Unmarshal(b, &filed); err != nil {
		return nil, 0, 0, err
	}
	b, err = os.ReadFile(filepath.Join(o.installed, "plugin.json"))
	if err != nil {
		return nil, 0, 0, err
	}
	var manifest manifestOf
	if err := json.Unmarshal(b, &manifest); err != nil {
		return nil, 0, 0, err
	}
	target := "source"
	if len(manifest.Targets) > 0 {
		target = manifest.Targets[0]
	}

	scratch := filepath.Join(o.base, "open", strconv.Itoa(at))
	if err := os.MkdirAll(scratch, 0o700); err != nil {
		return nil, 0, 0, err
	}
	config := []file{}
	var preview string
	// The configs and fixtures are record.json's, as the call lays them at the project's root.
	err = withCall(o.work, o.bundle, o.plan, c, func() error {
		put := func(name, to string) ([]byte, error) {
			data, err := os.ReadFile(filepath.Join(o.work, filepath.FromSlash(name)))
			if err != nil {
				return nil, err
			}
			return data, place(scratch, to, data)
		}
		for _, name := range c.call.Config {
			data, err := put(name, path.Base(name))
			if err != nil {
				return err
			}
			config = append(config, file{Path: path.Base(name), Data: data})
		}
		for _, name := range c.call.Fixtures {
			if _, err := put(name, name); err != nil {
				return err
			}
		}
		preview, err = previewed(run(o.work, o.env, o.gragas, recordArgs(o.installed, c.call)...))
		return err
	})
	if err != nil {
		return nil, 0, 0, err
	}
	if manifest.ResolveFrom != nil && o.node != "" {
		root, err := os.OpenRoot(scratch)
		if err != nil {
			return nil, 0, 0, err
		}
		defer func() { _ = root.Close() }()
		if err := confine.LinkFolder(root, filepath.Join(o.work, *manifest.ResolveFrom), *manifest.ResolveFrom); err != nil {
			return nil, 0, 0, err
		}
	}

	// A cache of the call's own, empty, so a time is not a kept cache's.
	env := []string{"GOCACHE=" + scratch + "-cache", "GOLANGCI_LINT_CACHE=" + scratch + "-lint"}
	if o.node != "" {
		env = append(env, "PATH="+o.node+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	want := "run"
	if c.call.Op == "entries" {
		want = "config"
	}
	var first planned
	ask := func(round int, have []result) (planned, error) {
		var next planned
		for i := range have {
			have[i] = moved(have[i], inTheFolder, scratch)
		}
		request, err := json.Marshal(map[string]any{"contract": filed.Contract, "features": filed.Features, "op": "plan", "body": map[string]any{
			"tool_version": filed.Body.ToolVersion, "scratch": scratch, "config": config, "have": have,
			"for": want, "target": target, "round": round, "fixtures": c.call.Fixtures,
		}})
		if err != nil {
			return next, err
		}
		stdout, stderr, exit, err := piped(scratch, nil, request, o.plugin)
		if err != nil {
			return next, err
		}
		var answered struct {
			OK    *planned        `json:"ok"`
			Error json.RawMessage `json:"error"`
		}
		if err := json.Unmarshal(stdout, &answered); err != nil || answered.OK == nil {
			return next, fmt.Errorf("plan ended at %d and answered %s %s", exit, stdout, stderr)
		}
		if round == 0 {
			first = *answered.OK
		}
		return *answered.OK, nil
	}
	do := func(s step) (result, error) {
		program, err := o.program(s.Program)
		if err != nil {
			return result{}, err
		}
		for _, f := range s.Place {
			if err := place(scratch, f.Path, f.Data); err != nil {
				return result{}, err
			}
		}
		fill := strings.NewReplacer("{scratch}", scratch, "{null}", os.DevNull)
		argv := make([]string, len(s.Argv))
		for i, a := range s.Argv {
			argv[i] = fill.Replace(a)
		}
		var stdin []byte
		if s.Stdin != nil {
			stdin = *s.Stdin
		}
		start := time.Now()
		stdout, stderr, exit, err := piped(scratch, env, stdin, program, argv...)
		took += time.Since(start)
		if err != nil {
			return result{}, err
		}
		got := result{Kind: "run", Exit: &exit, Stdout: (*blob)(&stdout), Stderr: (*blob)(&stderr)}
		for _, name := range s.Collect {
			data, err := os.ReadFile(filepath.Join(scratch, filepath.FromSlash(name)))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return result{}, err
			}
			got.Files = append(got.Files, file{Path: name, Data: data})
		}
		return moved(got, scratch, inTheFolder), nil
	}
	diffs, compared, err = replay(filed.Body.Have, ask, do)
	if err != nil {
		return nil, 0, took, err
	}
	if otherwise := printedOtherwise(preview, first); otherwise != "" {
		diffs = append([]string{otherwise}, diffs...)
	}
	return diffs, compared, took, nil
}

// program is the file a run step's program stands for.
func (o opener) program(id string) (string, error) {
	switch {
	case id == o.plan.Calls.Tool:
		return o.tool, nil
	case id == "go":
		return exec.LookPath("go")
	case o.plan.Pin.Npm && filepath.Base(id) == id:
		return filepath.Join(filepath.Dir(o.tool), id), nil
	}
	return "", fmt.Errorf("the job has no program %q", id)
}

// place writes one file of a step below the folder, and refuses a path that leaves it.
func place(folder, name string, data []byte) error {
	if !filepath.IsLocal(filepath.FromSlash(name)) {
		return fmt.Errorf("%q is no path in the run's folder", name)
	}
	to := filepath.Join(folder, filepath.FromSlash(name))
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return err
	}
	return os.WriteFile(to, data, 0o600)
}

// noTool is the verdict of a call in which no tool ran, which is not red.
const noTool = "no tool runs"

// declined is how plugin record ends without --apply: it showed what it would do, and did nothing.
const declined = 6

// previewed is what a run of plugin record without --apply printed.
func previewed(printed string, err error) (string, error) {
	var ended interface {
		error
		ExitCode() int
	}
	if errors.As(err, &ended) && ended.ExitCode() == declined {
		err = nil
	}
	return printed, err
}
