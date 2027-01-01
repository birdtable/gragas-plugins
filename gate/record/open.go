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
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/birdtable/go-files/appdirs"
	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-files/scratch"
	"github.com/birdtable/go-proc/proc"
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
func unlike(tool string, open, held result) []string {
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
		for _, l := range leftOut[tool] {
			if l.stream == name {
				a, b = l.pattern.ReplaceAll(a, []byte(l.as)), l.pattern.ReplaceAll(b, []byte(l.as))
			}
		}
		if !bytes.Equal(a, b) {
			out = append(out, fmt.Sprintf("%s differs (%d bytes with no block, %d behind it) %s", name, len(a), len(b), places(a, b)))
		}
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
func replay(tool string, filed []result, ask func(round int, have []result) (planned, error), do func(s step) (result, error)) ([]string, int, error) {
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
			for _, d := range unlike(tool, got, filed[at]) {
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

	// gragas finds its folders the same way.
	own, err := appdirs.HereWith("gragas", appdirs.XDG, os.Getenv)
	if err != nil {
		return nil, 0, 0, err
	}
	folder, done, err := runFolder(own.Cache)
	if err != nil {
		return nil, 0, 0, err
	}
	defer func() { err = errors.Join(err, done()) }()
	home := filepath.Join(o.base, "home", strconv.Itoa(at))
	if err := makeHome(home); err != nil {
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
			return data, place(folder, to, data)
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
		root, err := os.OpenRoot(folder)
		if err != nil {
			return nil, 0, 0, err
		}
		defer func() { _ = root.Close() }()
		if err := confine.LinkFolder(root, filepath.Join(o.work, *manifest.ResolveFrom), *manifest.ResolveFrom); err != nil {
			return nil, 0, 0, err
		}
	}

	search := os.Getenv("PATH")
	if o.node != "" {
		search = o.node + string(os.PathListSeparator) + search
	}
	env := toolEnv(search, os.Getenv("LANG"), home)
	want := "run"
	if c.call.Op == "entries" {
		want = "config"
	}
	var first planned
	ask := func(round int, have []result) (planned, error) {
		var next planned
		for i := range have {
			have[i] = moved(have[i], inTheFolder, folder)
		}
		request, err := json.Marshal(map[string]any{"contract": filed.Contract, "features": filed.Features, "op": "plan", "body": map[string]any{
			"tool_version": filed.Body.ToolVersion, "scratch": folder, "config": config, "have": have,
			"for": want, "target": target, "round": round, "fixtures": c.call.Fixtures,
		}})
		if err != nil {
			return next, err
		}
		stdout, stderr, exit, err := piped(folder, nil, request, o.plugin)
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
			if err := place(folder, f.Path, f.Data); err != nil {
				return result{}, err
			}
		}
		argv := filled(s.Argv, folder)
		var stdin []byte
		if s.Stdin != nil {
			stdin = *s.Stdin
		}
		start := time.Now()
		stdout, stderr, exit, err := piped(folder, env, stdin, program, argv...)
		took += time.Since(start)
		if err != nil {
			return result{}, err
		}
		got := result{Kind: "run", Exit: &exit, Stdout: (*blob)(&stdout), Stderr: (*blob)(&stderr)}
		for _, name := range s.Collect {
			data, err := os.ReadFile(filepath.Join(folder, filepath.FromSlash(name)))
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			if err != nil {
				return result{}, err
			}
			got.Files = append(got.Files, file{Path: name, Data: data})
		}
		return moved(got, folder, inTheFolder), nil
	}
	diffs, compared, err = replay(o.plan.Name, filed.Body.Have, ask, do)
	if err != nil {
		return nil, 0, took, err
	}
	if otherwise := printedOtherwise(preview, first); otherwise != "" {
		diffs = append([]string{otherwise}, diffs...)
	}
	return diffs, compared, took, nil
}

// filled is argv with the contract's words filled in: {scratch} is the run's folder, {null} reads as empty.
func filled(argv []string, folder string) []string {
	fill := strings.NewReplacer("{scratch}", folder, "{null}", os.DevNull)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = fill.Replace(a)
	}
	return out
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

// noTool starts the verdict of a call in which no tool ran, before the plugin's why where it gave one. As a
// refusal on both sides, it is red for a call of the job's own alone.
const noTool = "no tool runs"

// refusedBoth starts the verdict of a call the plugin refuses over the same outputs with the block and
// without it, before the plugin's why. It is not red for a recorded call, and red for a call of the job's
// own, which is there to show an answer.
const refusedBoth = "the plugin refuses on both sides"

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

// shown is the most places of one difference the table shows, and most the most pieces compared one by one.
const (
	shown = 8
	most  = 4_000_000
)

// pieces cuts b after each newline, space and comma, so a difference is found where it lies.
func pieces(b []byte) [][]byte {
	var out [][]byte
	from := 0
	for i, c := range b {
		if c == '\n' || c == ' ' || c == ',' {
			out = append(out, b[from:i+1])
			from = i + 1
		}
	}
	return append(out, b[from:])
}

// places says every place where a and b differ, up to shown of them, and how many more there are.
func places(a, b []byte) string {
	x, y := pieces(a), pieces(b)
	from := 0
	for len(x) > 0 && len(y) > 0 && bytes.Equal(x[0], y[0]) {
		from += len(x[0])
		x, y = x[1:], y[1:]
	}
	for len(x) > 0 && len(y) > 0 && bytes.Equal(x[len(x)-1], y[len(y)-1]) {
		x, y = x[:len(x)-1], y[:len(y)-1]
	}
	// same[i][j] is the most pieces x[i:] and y[j:] have in common, in order.
	var same [][]int
	if len(x)*len(y) <= most {
		same = make([][]int, len(x)+1)
		for i := range same {
			same[i] = make([]int, len(y)+1)
		}
		for i := len(x) - 1; i >= 0; i-- {
			for j := len(y) - 1; j >= 0; j-- {
				if bytes.Equal(x[i], y[j]) {
					same[i][j] = same[i+1][j+1] + 1
				} else {
					same[i][j] = max(same[i+1][j], same[i][j+1])
				}
			}
		}
	}
	near := func(s []byte, at, length int) string {
		return fmt.Sprintf("%q", s[max(0, at-40):min(len(s), at+min(length, 80)+20)])
	}
	var out []string
	count, i, j, atA, atB := 0, 0, 0, from, from
	lenA, lenB := 0, 0
	end := func() {
		if lenA+lenB == 0 {
			return
		}
		if count++; count <= shown {
			out = append(out, fmt.Sprintf("at byte %d: %s against %s", atA, near(a, atA, lenA), near(b, atB, lenB)))
		}
		atA, atB, lenA, lenB = atA+lenA, atB+lenB, 0, 0
	}
	for i < len(x) || j < len(y) {
		switch {
		case same != nil && i < len(x) && j < len(y) && bytes.Equal(x[i], y[j]):
			end()
			atA, atB = atA+len(x[i]), atB+len(y[j])
			i, j = i+1, j+1
		case j == len(y) || i < len(x) && (same == nil || same[i+1][j] >= same[i][j+1]):
			lenA += len(x[i])
			i++
		default:
			lenB += len(y[j])
			j++
		}
	}
	end()
	if count > shown {
		out = append(out, fmt.Sprintf("and %d more places", count-shown))
	}
	if same == nil {
		out = append(out, "(too long to set side by side: all that lies between the first and the last difference)")
	}
	return strings.Join(out, "; ")
}

// left is one field not compared: in which output, its exact form, and what it is written as on both sides.
type left struct {
	stream, what string
	pattern      *regexp.Regexp
	as           string
}

// leftOut is what is not compared, by tool: fields that differ between any two runs of it.
var leftOut = map[string][]left{
	"gitleaks": {
		{"stderr", "the time of day of a log line", regexp.MustCompile(`(?m)^((?:\x1b\[90m)?)\d{1,2}:\d\d[AP]M((?:\x1b\[0m)? (?:DBG|INF|WRN) )`), "${1}<time>$2"},
		{"stderr", "the time the scan took", regexp.MustCompile(`(?m)( INF scanned ~\d+ bytes \([^)\n]*\) in )\d+(?:\.\d+)?(?:ns|µs|ms|s)$`), "$1<elapsed>"},
	},
	"jscpd": {
		{"file gragas-jscpd-report/jscpd-report.json", "the report's detectionDate", regexp.MustCompile(`("detectionDate": ?")\d{4}-\d\d-\d\dT\d\d[:]\d\d[:]\d\d(?:\.\d+)?Z"`), `$1<date>"`},
	},
}

// toolEnv is the whole environment gragas gives a run of a tool (Tool.env in its internal/host/tool/run.go),
// but for what belongs to the block: PATH, LANG, the system's names, a home of the run's own, and Go's four.
func toolEnv(path, lang, home string) []string {
	var env []string
	if path != "" {
		env = append(env, "PATH="+path)
	}
	if lang != "" {
		env = append(env, "LANG="+lang)
	}
	env = append(env, proc.SystemEnv()...)
	env = append(env, proc.HomeEnv(home)...)
	return append(env, "GOENV=off", "GOTOOLCHAIN=local", "GOFLAGS=-modcacherw", "GOWORK=off")
}

// makeHome makes the folders of a home that the environment names.
func makeHome(home string) error {
	for _, kv := range proc.HomeEnv(home) {
		_, folder, _ := strings.Cut(kv, "=")
		if rel, err := filepath.Rel(home, folder); err != nil || !filepath.IsLocal(rel) {
			continue
		}
		if err := os.MkdirAll(folder, 0o700); err != nil {
			return err
		}
	}
	return nil
}

// runFolder is where the job runs a call's steps: a folder whose path is as long as the one gragas makes
// below its cache folder cache, since a tool may wrap its output by the length of a path.
func runFolder(cache string) (folder string, done func() error, err error) {
	// "openrun" is as long as gragas's "scratch", and "box-" is its prefix.
	base := filepath.Join(cache, "openrun")
	if err := os.MkdirAll(base, 0o700); err != nil {
		return "", nil, err
	}
	root, err := os.OpenRoot(base)
	if err != nil {
		return "", nil, err
	}
	made, err := scratch.Make(root, "box-")
	if err != nil {
		return "", nil, errors.Join(err, root.Close())
	}
	return filepath.Join(base, made.Name()), func() error { return errors.Join(made.Remove(), root.Close()) }, nil
}
