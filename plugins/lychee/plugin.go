package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/sarif"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
)

// Lychee provides plan, entries, findings and preset. It has no rank: online and offline check different things.
type Lychee struct{ plugin.Unsupported }

const (
	program = "lychee"
	// entryKey is the one entry: lychee has no id for a check, so the key is the setting that picks the run's mode.
	entryKey = "offline"
	// emptyName is the config a run with none of the project's places and names, so that lychee finds no other.
	emptyName = "gragas.lychee.toml"
	// presetName is the file the preset op writes, the one the manifest places and its setting names.
	presetName = "shared.lychee.toml"
	// ignoreName is the file of exclusions lychee reads by itself from the folder it runs in.
	ignoreName = ".lycheeignore"
	// cacheName is the file of answers lychee reads by itself from the folder it runs in where the cache is on.
	cacheName = ".lycheecache"
	// noFile is a glob that matches nothing, for the round that only loads the config.
	noFile = "gragas-none-*.md"
)

// optionKeys are the settings of the link check an entry carries as its options, and the preset writes.
var optionKeys = []string{
	"accept", "accept_timeouts", "base_url", "cache", "default_extension", "exclude", "exclude_all_private",
	"exclude_link_local", "exclude_loopback", "exclude_path", "exclude_private", "extensions", "fallback_extensions",
	"include", "include_fragments", "include_mail", "include_verbatim", "include_wikilinks", "index_files",
	"insecure", "max_cache_age", "max_redirects", "max_retries", "method", "min_tls", "remap", "require_https",
	"root_dir", "scheme", "skip_missing", "timeout",
}

// Plan is one round, for the config and for a run alike:
//
//	config: lychee over no file, so a config the tool will not load is told apart
//	run:    lychee over each fixture, with its JSON report on stdout
//
// Both read .lycheeignore and .lycheecache, which lychee obeys and the plugin does not serve. The reads stand after
// the run, which so keeps its place in a recording.
func (Lychee) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if req.Target != "source" && req.Target != "prose" {
		return wire.PlanResponse{}, plugin.Unsupportedf("this plugin serves the source and prose targets, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if req.Round != 0 {
		return wire.PlanResponse{}, plugin.Bugf("round %d has no step: the plan is done at round 0", req.Round)
	}
	run := &wire.Run{Program: program, Level: wire.LevelIsolated, Argv: []string{"--format", "json", "--no-progress"}}
	for _, f := range s.files {
		run.Argv = append(run.Argv, "--config", f)
	}
	if len(s.files) == 0 {
		run.Argv = append(run.Argv, "--config", emptyName)
		run.Place = []wire.File{{Path: emptyName, Data: wire.Bytes{Data: []byte{}}}}
	}
	// lychee reads a config without the key as online, so the run says offline itself.
	if s.offline() {
		run.Argv = append(run.Argv, "--offline")
	}
	run.Argv = append(run.Argv, "--")
	if req.For == wire.ForConfig {
		run.Argv = append(run.Argv, noFile)
		return planned(run), nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to check")
	}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		if f == "-" || strings.ContainsAny(f, "*?[{") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "lychee would read the fixture %q as its input stream or a pattern, not as one file", f)
		}
		if strings.EqualFold(f, emptyName) || slices.ContainsFunc(s.files, func(n string) bool { return strings.EqualFold(n, f) }) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has the name of a config file", f)
		}
		run.Argv = append(run.Argv, f)
	}
	return planned(run), nil
}

// planned is the one round: the run, and the reads of the two files lychee finds by itself.
func planned(run *wire.Run) wire.PlanResponse {
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}, {Read: &wire.Read{Glob: ignoreName}}, {Read: &wire.Read{Glob: cacheName}}}}
}

// ignoring says why what was gathered cannot be answered for: an ignore or cache file with anything in it takes links
// out of the check, and neither the entry nor the preset says which. It is "" where there is none, or an empty one.
func ignoring(have []wire.Result) string {
	for _, r := range have {
		for _, f := range r.Files {
			if r.Kind == wire.KindRead && f.Path == cacheName && len(f.Data.Data) > 0 {
				return cacheName + " is not empty: lychee takes a link it holds as answered and does not check it, so remove the file"
			}
			if r.Kind == wire.KindRead && f.Path == ignoreName && len(f.Data.Data) > 0 {
				return ignoreName + " is not empty: lychee reads it by itself and checks no link it matches, and the plugin does not read it, so move what it holds to exclude in the config"
			}
		}
	}
	return ""
}

// passedOver says why a warning on stderr tells of a file lychee did not read: the report has no count of them. It is
// "" where no warning names a fixture or an unreadable content.
func passedOver(stderr string, fixtures []string) string {
	for line := range strings.Lines(stderr) {
		if strings.Contains(line, "invalid UTF-8") {
			return "lychee passed over a file that is not valid UTF-8"
		}
		if !strings.Contains(line, "WARN") {
			continue
		}
		for _, f := range fixtures {
			// Lychee on Windows may print the name with \.
			if strings.Contains(line, f) || strings.Contains(line, strings.ReplaceAll(f, "/", `\`)) {
				return "lychee warns about the fixture " + f + ", so it may not have read it"
			}
		}
	}
	return ""
}

// report is lychee's JSON report: the fields the plugin reads.
type report struct {
	Errors   *int              `json:"errors"`
	Failed   map[string][]link `json:"error_map"`
	TimedOut map[string][]link `json:"timeout_map"`
}

type link struct {
	URL    string `json:"url"`
	Status struct {
		Text string `json:"text"`
	} `json:"status"`
	Span struct {
		Line   int `json:"line"`
		Column int `json:"column"`
	} `json:"span"`
}

func readReport(run *wire.Result) (report, bool) {
	var r report
	err := json.Unmarshal([]byte(run.Stdout.Text()), &r)
	return r, err == nil && r.Errors != nil && r.Failed != nil
}

// Entries is the one entry, the mode links are checked in, with the settings that shape the check. The config
// round's run must have loaded the config, or the entries are unreadable.
func (Lychee) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if req.Target != "source" && req.Target != "prose" {
		return wire.EntriesResponse{}, plugin.Unsupportedf("this plugin serves the source and prose targets, not %s", req.Target)
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of lychee with the config in what was gathered")
	}
	if exit := exitOf(run); exit != 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "lychee did not load the config: %s", failure(run, exit, req.Scratch))
	}
	if why := ignoring(req.Have); why != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "%s", why)
	}
	e := wire.Entry{Key: entryKey, On: true, Severity: wire.SeverityError}
	if e.Value, err = json.Marshal(s.offline()); err != nil {
		return wire.EntriesResponse{}, plugin.Bugf("the mode does not marshal: %v", err)
	}
	options := map[string]any{}
	for _, k := range optionKeys {
		if v, set := s.keys[k]; set {
			options[k] = v
		}
	}
	if len(options) > 0 {
		if e.Options, err = json.Marshal(options); err != nil {
			return wire.EntriesResponse{}, plugin.Refusedf("/config", "the settings are not JSON")
		}
	}
	return wire.EntriesResponse{Entries: []wire.Entry{e}}, nil
}

// Findings reads the run's JSON report: each link that failed or timed out is a finding, keyed by the one entry. A
// run that did not exit 0 or 2 with a report did not run, and neither did one that reports a file that is no fixture.
func (Lychee) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	notRun := func(why string) (wire.FindingsResponse, error) {
		return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}, nil
	}
	if why := ignoring(req.Have); why != "" {
		return notRun(why)
	}
	if run.Cut != nil && *run.Cut {
		return notRun("lychee's output was cut short, so it is not the whole run")
	}
	s, err := readConfig(req.Config)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	for _, f := range req.Fixtures {
		full := path.Join(req.Scratch, f)
		if slices.ContainsFunc(s.leftOut, func(re *regexp.Regexp) bool { return re.MatchString(f) || re.MatchString(full) }) {
			return notRun(fmt.Sprintf("exclude_path leaves out the fixture %s, so lychee did not read it", f))
		}
	}
	// lychee says so for any input it passed over.
	if strings.Contains(run.Stderr.Text(), "No files found for this input source") {
		return notRun("lychee found no file to read for one of the fixtures")
	}
	if why := passedOver(run.Stderr.Text(), req.Fixtures); why != "" {
		return notRun(why)
	}
	exit := exitOf(run)
	r, ok := readReport(run)
	if (exit != 0 && exit != 2) || !ok {
		return notRun(failure(run, exit, req.Scratch))
	}
	out := []wire.Finding{}
	for _, failed := range []map[string][]link{r.Failed, r.TimedOut} {
		for _, name := range slices.Sorted(maps.Keys(failed)) {
			if !slices.Contains(req.Fixtures, name) {
				return notRun(fmt.Sprintf("lychee reported a finding at %s, which is no fixture", scratch.Text(name, req.Scratch)))
			}
			for _, l := range failed[name] {
				url := l.URL
				if strings.HasPrefix(url, "file:") {
					url = sarif.Path(url, req.Scratch)
				}
				out = append(out, wire.Finding{Key: entryKey, Message: url + ": " + scratch.Text(l.Status.Text, req.Scratch),
					Path: name, Line: max(l.Span.Line, 0), Column: max(l.Span.Column, 0), Severity: wire.SeverityError})
			}
		}
	}
	// A report that counts a failure it does not place is not a clean run.
	if exit == 2 && len(out) == 0 {
		return notRun("lychee failed and its report names no link")
	}
	slices.SortStableFunc(out, func(a, b wire.Finding) int {
		if c := strings.Compare(a.Path, b.Path); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Message, b.Message)
	})
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// lastRun is the last run among the results, nil when there is none.
func lastRun(have []wire.Result) *wire.Result {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind == wire.KindRun {
			return &have[i]
		}
	}
	return nil
}

func exitOf(run *wire.Result) int {
	if run.Exit == nil {
		return -1
	}
	return *run.Exit
}

// failure says why a run is not one that finished, with the first line it printed on stderr.
func failure(run *wire.Result, exit int, dir string) string {
	why := fmt.Sprintf("lychee exited %d and gave no whole report", exit)
	line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n")
	if line != "" {
		why += ": " + scratch.Text(line, dir)
	}
	return why
}

// given is whether a request's value or options hold anything but null.
func given(v wire.Value) bool {
	t := strings.TrimSpace(string(v))
	return t != "" && t != "null"
}

// tomlValue is a JSON value as TOML writes it: a whole number stays whole, and a null has no TOML form.
func tomlValue(v any) (any, bool) {
	switch v := v.(type) {
	case nil:
		return nil, false
	case json.Number:
		if i, err := v.Int64(); err == nil {
			return i, true
		}
		f, err := v.Float64()
		return f, err == nil
	case []any:
		out := make([]any, len(v))
		for i, x := range v {
			y, ok := tomlValue(x)
			if !ok {
				return nil, false
			}
			out[i] = y
		}
		return out, true
	case map[string]any:
		return nil, false
	}
	return v, true
}

// markGenerated is the mark when the request names none.
const markGenerated = "Generated by gragas from the rulebook. Regenerate it, never change it by hand."

// Preset writes the shared config: the mark in its first line, then the mode and its settings. lychee merges the
// configs it is given, so a project's own lies over it.
func (Lychee) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	keys := map[string]any{}
	for i, e := range req.Entries {
		if e.Target != "source" && e.Target != "prose" {
			return wire.PresetResponse{}, plugin.Refusedf(fmt.Sprintf("/entries/%d/target", i), "lychee checks source and prose alone, and %s is an entry of the %s target", e.Key, e.Target)
		}
		at := fmt.Sprintf("/entries/%d", i)
		if e.Key != entryKey {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is no key of lychee: the one key is %s", e.Key, entryKey)
		}
		if i > 0 {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%s is given twice", entryKey)
		}
		if e.Off {
			return wire.PresetResponse{}, plugin.Refusedf(at, "lychee has no setting that turns its link check off")
		}
		if e.Severity != wire.SeverityError {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "lychee reports every broken link as an error, and %s asks %q", e.Key, e.Severity)
		}
		var offline *bool
		if !given(e.Value) || json.Unmarshal(e.Value, &offline) != nil {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "the value of %s is true or false", e.Key)
		}
		keys[entryKey] = *offline
		if !given(e.Options) {
			continue
		}
		var options map[string]any
		d := json.NewDecoder(bytes.NewReader(e.Options))
		d.UseNumber()
		if err := d.Decode(&options); err != nil {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "the options of %s are not a mapping", e.Key)
		}
		for k, v := range options {
			if !slices.Contains(optionKeys, k) {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "%s is no setting the preset writes, which are %s", k, strings.Join(optionKeys, ", "))
			}
			value, ok := tomlValue(v)
			if !ok {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "%s has a value the preset does not write", k)
			}
			if k == "cache" && value == true {
				return wire.PresetResponse{}, plugin.Refusedf(at+"/options", "cache = true is not written: the plugin refuses a config that holds it")
			}
			keys[k] = value
		}
	}
	mark := req.Mark
	if mark == "" {
		mark = markGenerated
	}
	// The mark is a comment, which a line break would end, and TOML allows no other control character in one.
	if strings.ContainsFunc(mark, func(r rune) bool { return r < 0x20 || r == 0x7f }) {
		return wire.PresetResponse{}, plugin.Refusedf("/mark", "the mark is written as a comment on one line, and holds a control character")
	}
	b, err := toml.Marshal(keys)
	if err != nil {
		return wire.PresetResponse{}, plugin.Bugf("the preset does not marshal: %v", err)
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: "# " + mark + "\n" + string(b)}}}, nil
}
