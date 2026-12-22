package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Biome provides plan, entries, findings and preset. It has no rank: a rule's options name no scale.
type Biome struct{ plugin.Unsupported }

const (
	presetName = "gragas.jsonc"
	// maxRounds bounds the reads of a config's files: each round reads one level of the extends chain.
	maxRounds = 8
)

// linted matches the fixtures Biome lints. It counts any other file as checked and says nothing of it.
var linted = regexp.MustCompile(`(?i)\.(?:js|jsx|mjs|cjs|ts|tsx|mts|cts|json|jsonc|css|graphql|gql)$`)

// ruleName is a rule as this plugin keys it: its group and its name, as in suspicious/noDebugger.
var ruleName = regexp.MustCompile(`^[a-z0-9]+/[A-Za-z0-9]+$`)

func source(target wire.Target) error {
	if target != "source" {
		return plugin.Unsupportedf("this plugin serves the source target, not %s", target)
	}
	return nil
}

func isRootName(p string) bool { return p == "biome.json" || p == "biome.jsonc" }

// isDottedName is a config file's name with a leading dot, which Biome may read on its own and this plugin does not
// judge, so none is taken: not as a config, not as an extended file and not as a fixture.
func isDottedName(p string) bool {
	base := strings.ToLower(path.Base(p))
	return base == ".biome.json" || base == ".biome.jsonc"
}

// setting is one rule as the config files write it.
type setting struct {
	level   string
	options json.RawMessage
}

// configs is the config of a request: the root file and every file its extends chain reaches.
type configs struct {
	// files are the bytes known, from the request and from what was read.
	files map[string]wire.File
	// sent are the paths the request itself brought, which the engine places.
	sent    map[string]bool
	root    string
	used    []string
	missing []string
	rules   map[string]setting
	// groups are the groups a file sets with one level for all their rules.
	groups map[string]string
	// off is linter.enabled false.
	off bool
	// langOff are the languages whose own linter a file switches off.
	langOff map[string]bool
	// includes is linter.includes, nil when no file sets it.
	includes []string
	// narrow is the first list of includes that may leave files out, by its key.
	narrow string
}

// languages are the four languages with a linter switch of their own, each by its key in a config, its name in
// rage's report, and the files it lints.
var languages = []struct {
	key, name string
	files     *regexp.Regexp
}{
	{"javascript", "JavaScript", regexp.MustCompile(`(?i)\.(?:js|jsx|mjs|cjs|ts|tsx|mts|cts)$`)},
	{"json", "JSON", regexp.MustCompile(`(?i)\.(?:json|jsonc)$`)},
	{"css", "CSS", regexp.MustCompile(`(?i)\.css$`)},
	{"graphql", "GraphQL", regexp.MustCompile(`(?i)\.(?:graphql|gql)$`)},
}

// gather reads the closure of the root config. A file of the chain that is not known yet is listed in missing, and the
// settings are whole only when missing is empty.
func gather(g wire.Gathered) (*configs, error) {
	if err := plugin.RefuseUnsafePaths(g.Config); err != nil {
		return nil, err
	}
	c := &configs{files: map[string]wire.File{}, sent: map[string]bool{}, rules: map[string]setting{}, groups: map[string]string{}, langOff: map[string]bool{}}
	for i, f := range g.Config {
		at := fmt.Sprintf("/config/%d/path", i)
		if isDottedName(f.Path) {
			return nil, plugin.Refusedf(at, "this plugin does not read %s: name the config biome.json or biome.jsonc", f.Path)
		}
		if isRootName(f.Path) {
			if c.root != "" {
				return nil, plugin.Refusedf(at, "Biome reads one config, and %s is a second", f.Path)
			}
			c.root = f.Path
		} else if isRootName(path.Base(f.Path)) {
			return nil, plugin.Refusedf(at, "this plugin does not read the nested config %s", f.Path)
		}
		if f.Data == nil {
			return nil, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB)", f.Path)
		}
		c.files[f.Path] = wire.File{Path: f.Path, Data: *f.Data}
		c.sent[f.Path] = true
	}
	for _, r := range g.Have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			c.files[f.Path] = f
		}
	}
	if c.root == "" {
		if len(g.Config) > 0 {
			return nil, plugin.Refusedf("/config/0/path", "no biome.json or biome.jsonc among the config files")
		}
		return c, nil
	}
	if err := c.walk(c.root, nil); err != nil {
		return nil, err
	}
	return c, nil
}

// document is the part of a config this plugin reads.
type document struct {
	extends  json.RawMessage
	plugins  []json.RawMessage
	enabled  *bool
	includes []string
	files    []string
	rules    map[string]json.RawMessage
	langs    map[string]bool
}

// decode reads a config by its keys in their exact case, as Biome takes them.
func decode(data []byte) (document, error) {
	d := document{langs: map[string]bool{}}
	if err := once(data); err != nil {
		return d, err
	}
	var top, linter, files map[string]json.RawMessage
	if err := json.Unmarshal(data, &top); err != nil {
		return d, err
	}
	if _, ok := top["overrides"]; ok {
		return d, errors.New("it has overrides, which this plugin does not read")
	}
	d.extends = top["extends"]
	err := errors.Join(into(top, "plugins", &d.plugins), into(top, "linter", &linter))
	err = errors.Join(err, into(linter, "enabled", &d.enabled), into(linter, "includes", &d.includes), into(linter, "rules", &d.rules))
	err = errors.Join(err, into(top, "files", &files), into(files, "includes", &d.files))
	for _, l := range languages {
		var lang, own map[string]json.RawMessage
		var enabled *bool
		err = errors.Join(err, into(top, l.key, &lang), into(lang, "linter", &own), into(own, "enabled", &enabled))
		if enabled != nil {
			d.langs[l.name] = *enabled
		}
	}
	return d, err
}

// into decodes the value of key, when the object has it.
func into(object map[string]json.RawMessage, key string, v any) error {
	raw, ok := object[key]
	if !ok {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}
	return nil
}

// once refuses a key written twice in one object: which of the two Biome takes is not ours to guess.
func once(data []byte) error {
	if !json.Valid(data) {
		return errors.New("it is no JSON")
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	var value func() error
	value = func() error {
		token, err := dec.Token()
		if err != nil {
			return err
		}
		open, ok := token.(json.Delim)
		if !ok {
			return nil
		}
		seen := map[string]bool{}
		for dec.More() {
			if open == '{' {
				key, err := dec.Token()
				if err != nil {
					return err
				}
				name, _ := key.(string)
				if seen[name] {
					return fmt.Errorf("the key %q is written twice", name)
				}
				seen[name] = true
			}
			if err := value(); err != nil {
				return err
			}
		}
		_, err = dec.Token()
		return err
	}
	return value()
}

// walk applies one file after the files it extends, in their order: a later setting of a rule wins, and one that is a
// level alone keeps the options set before it, as Biome merges them.
func (c *configs) walk(name string, stack []string) error {
	at := "/body/config"
	if slices.Contains(stack, name) {
		return plugin.Refusedf(at, "%s extends itself", name)
	}
	f, ok := c.files[name]
	if !ok {
		if !slices.Contains(c.missing, name) {
			c.missing = append(c.missing, name)
		}
		return nil
	}
	if !slices.Contains(c.used, name) {
		c.used = append(c.used, name)
	}
	doc, err := decode(plain(f.Data.Data))
	if err != nil {
		return plugin.Refusedf(at, "%s is not a config this plugin reads: %v", name, err)
	}
	// Which folder Biome resolves an extended file's plugin from is in no recorded case, so only the root's is placed.
	if len(doc.plugins) > 0 && len(stack) > 0 {
		return plugin.Refusedf(at, "%s loads a Biome plugin: this plugin takes plugins from the root config alone", name)
	}
	for _, entry := range doc.plugins {
		grit, err := gritFile(name, entry)
		if err != nil {
			return err
		}
		list := &c.used
		if _, ok := c.files[grit]; !ok {
			list = &c.missing
		}
		// One file may be named in two spellings: it is read and placed once.
		if !slices.Contains(*list, grit) {
			*list = append(*list, grit)
		}
	}
	var extends []string
	if len(doc.extends) > 0 && json.Unmarshal(doc.extends, &extends) != nil {
		return plugin.Refusedf(at, "the extends of %s is not a list of files", name)
	}
	for _, e := range extends {
		isFile := strings.HasPrefix(e, ".") || strings.HasSuffix(e, ".json") || strings.HasSuffix(e, ".jsonc")
		if !isFile || strings.HasPrefix(e, "@") || path.IsAbs(e) || strings.ContainsAny(e, `*?[]{}\`) {
			return plugin.Refusedf(at, "%s extends %q: this plugin follows relative paths, not packages", name, e)
		}
		next := path.Join(path.Dir(name), e)
		if next == ".." || strings.HasPrefix(next, "../") || isRootName(path.Base(next)) || isDottedName(next) {
			return plugin.Refusedf(at, "%s extends %q, which leaves the project or is a config of Biome's own name", name, e)
		}
		if err := c.walk(next, append(stack, name)); err != nil {
			return err
		}
	}
	if doc.enabled != nil {
		c.off = !*doc.enabled
	}
	for lang, on := range doc.langs {
		c.langOff[lang] = !on
	}
	if doc.includes != nil {
		c.includes = doc.includes
	}
	// Any file of the chain counts: how Biome merges two lists is not read here.
	if c.narrow == "" && !everything(doc.includes) {
		c.narrow = "linter.includes"
	}
	if c.narrow == "" && !everything(doc.files) {
		c.narrow = "files.includes"
	}
	for group, raw := range doc.rules {
		var rules map[string]json.RawMessage
		if group == "recommended" || group == "all" || group == "preset" {
			continue
		}
		if json.Unmarshal(raw, &rules) != nil {
			var word string
			if err := json.Unmarshal(raw, &word); err != nil {
				return plugin.Refusedf(at, "%s sets the group %s to neither a level nor an object", name, group)
			}
			// A level for the whole group replaces what was set in it before.
			maps.DeleteFunc(c.rules, func(key string, _ setting) bool { return strings.HasPrefix(key, group+"/") })
			c.groups[group] = word
			continue
		}
		delete(c.groups, group)
		for rule, value := range rules {
			if rule == "recommended" || rule == "all" || rule == "preset" {
				continue
			}
			key := group + "/" + rule
			s := c.rules[key]
			if json.Unmarshal(value, &s.level) != nil {
				var long map[string]json.RawMessage
				s.level = ""
				if err := errors.Join(json.Unmarshal(value, &long), into(long, "level", &s.level)); err != nil {
					return plugin.Refusedf(at, "%s sets %s to neither a level nor an object", name, key)
				}
				if options := long["options"]; len(options) > 0 {
					s.options = options
				}
			}
			c.rules[key] = s
		}
	}
	return nil
}

// gritFile is the path of the GritQL file an entry of "plugins" names. A GritQL pattern only matches: no Biome version
// that lets one import or call other code may be pinned while this plugin places it. Every other kind of plugin is
// code, or a folder of files the plan does not know.
func gritFile(name string, entry json.RawMessage) (string, error) {
	var p string
	// null unmarshals into a string without an error, and leaves it empty.
	if json.Unmarshal(entry, &p) != nil || !strings.HasSuffix(p, ".grit") || path.Base(p) == ".grit" || path.IsAbs(p) ||
		strings.ContainsAny(p, `*?[]{}\`) || slices.Contains(strings.Split(p, "/"), "..") {
		return "", plugin.Refusedf("/body/config", "%s loads the plugin %s: this plugin takes a relative path to a .grit file, with no .. and no glob", name, entry)
	}
	return path.Join(path.Dir(name), p), nil
}

// everything is whether a list of includes plainly leaves no file out: unset, or "**" with no negated pattern.
func everything(list []string) bool {
	negated := func(p string) bool { return strings.HasPrefix(p, "!") }
	return list == nil || slices.Contains(list, "**") && !slices.ContainsFunc(list, negated)
}

// plain is JSONC as JSON: comments and trailing commas taken out, strings untouched.
func plain(in []byte) []byte {
	out := make([]byte, 0, len(in))
	comma := -1 // where out holds a comma that only space and comments have followed.
	for i := 0; i < len(in); i++ {
		b := in[i]
		switch {
		case b == '"':
			j := i + 1
			for ; j < len(in) && in[j] != '"'; j++ {
				if in[j] == '\\' {
					j++
				}
			}
			end := min(j+1, len(in))
			out = append(out, in[i:end]...)
			i, comma = end-1, -1
		case b == '/' && i+1 < len(in) && in[i+1] == '/':
			for i+1 < len(in) && in[i+1] != '\n' {
				i++
			}
		case b == '/' && i+1 < len(in) && in[i+1] == '*':
			for i += 2; i+1 < len(in) && (in[i] != '*' || in[i+1] != '/'); i++ {
			}
			i++
			out = append(out, ' ')
		default:
			if (b == '}' || b == ']') && comma >= 0 {
				out[comma] = ' '
			}
			if b == ',' {
				comma = len(out)
			} else if b != ' ' && b != '\t' && b != '\r' && b != '\n' {
				comma = -1
			}
			out = append(out, b)
		}
	}
	return out
}

// place is what a run needs beside the files the engine places: the files read, or an empty config where the project
// has none, so that Biome takes its own defaults from the scratch folder and looks no further.
func (c *configs) place() []wire.File {
	if c.root == "" {
		return []wire.File{{Path: "biome.json", Data: wire.Bytes{Data: []byte("{}\n")}}}
	}
	var files []wire.File
	for _, name := range c.used {
		if !c.sent[name] {
			files = append(files, c.files[name])
		}
	}
	return files
}

// Plan reads one level of the extends chain a round, and then runs: `rage --linter` for the rules that are on, or
// `lint` over the fixtures.
func (Biome) Plan(req wire.PlanRequest) (wire.PlanResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.PlanResponse{}, err
	}
	c, err := gather(req.Gathered)
	if err != nil {
		return wire.PlanResponse{}, err
	}
	if len(c.missing) > 0 {
		empty := slices.ContainsFunc(req.Have, func(r wire.Result) bool { return r.Kind == wire.KindRead && len(r.Files) == 0 })
		if empty || req.Round >= maxRounds {
			return wire.PlanResponse{}, plugin.Refusedf("/body/config", "the config names %s, which was not found", c.missing[0])
		}
		steps := []wire.Step{}
		for _, name := range c.missing {
			steps = append(steps, wire.Step{Read: &wire.Read{Glob: name}})
		}
		return wire.PlanResponse{Steps: steps}, nil
	}
	run := &wire.Run{Program: "biome", Level: wire.LevelIsolated, Place: c.place()}
	if req.For == wire.ForConfig {
		run.Argv = []string{"rage", "--linter", "--config-path", "{scratch}"}
		return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
	}
	if len(req.Fixtures) == 0 {
		return wire.PlanResponse{}, plugin.Refusedf("/body/fixtures", "a run needs a file to lint")
	}
	run.Argv = []string{"lint", "--config-path", "{scratch}", "--vcs-enabled=false", "--colors=off", "--reporter=json", "--max-diagnostics=none"}
	for i, f := range req.Fixtures {
		at := fmt.Sprintf("/body/fixtures/%d", i)
		if err := plugin.RefuseUnsafePath(0, f); err != nil {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is not a plain relative path inside the project", f)
		}
		// In any case: on a file system that folds case, the fixture and the config would be one file.
		own := func(name string) bool { return strings.EqualFold(name, f) }
		if isRootName(strings.ToLower(path.Base(f))) || isDottedName(f) || slices.ContainsFunc(c.used, own) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q is a config file of the run's own", f)
		}
		if !linted.MatchString(f) {
			return wire.PlanResponse{}, plugin.Refusedf(at, "Biome does not lint %q", f)
		}
		if strings.ContainsAny(f, "{}") {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the fixture %q has a brace, which the engine takes for a placeholder", f)
		}
		if why := c.unlinted(f); why != "" {
			return wire.PlanResponse{}, plugin.Refusedf(at, "the config leaves %q unlinted: %s", f, why)
		}
		run.Argv = append(run.Argv, "{scratch}/"+f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}, nil
}

// unlinted is why the config plainly keeps Biome's linter off a fixture, or "".
func (c *configs) unlinted(fixture string) string {
	if c.off {
		return "linter.enabled is false"
	}
	for _, l := range languages {
		if c.langOff[l.name] && l.files.MatchString(fixture) {
			return l.key + ".linter.enabled is false"
		}
	}
	if included, plain := c.included(fixture); plain && !included {
		return "linter.includes leaves it out"
	}
	return ""
}

// included is whether linter.includes takes a fixture, and whether its patterns are ones this plugin reads: "**", a
// path, and "!" before a path. Of a list with a glob, with a negated path not written plainly, or that takes a file
// again below a folder it left out, it says nothing.
// Biome's globs keep case, so a path takes a fixture only byte for byte; a negated path leaves out a folder's files
// too, and in any case of letters, which errs on the side of running nothing. A fixture that no pattern takes or
// leaves out in these words is one it says nothing of.
func (c *configs) included(fixture string) (included, plain bool) {
	if c.includes == nil {
		return true, true
	}
	folder := false // a folder above the fixture is left out
	for _, pattern := range c.includes {
		if pattern == "**" {
			if folder {
				return false, false
			}
			included, plain = true, true
			continue
		}
		name, not := strings.CutPrefix(pattern, "!")
		name = strings.TrimPrefix(name, "./")
		if strings.ContainsAny(name, `*?[{\!`) || not && (name != path.Clean(name) || name == "." || strings.HasPrefix(name, "/")) {
			return false, false
		}
		switch {
		case not && under(fixture, name):
			included, plain = false, true
			folder = folder || !strings.EqualFold(name, fixture)
		case !not && name == fixture:
			if folder {
				return false, false
			}
			included, plain = true, true
		}
	}
	return included, plain
}

// under is whether a fixture is the path name or lies below it, in any case of letters.
func under(fixture, name string) bool {
	head := fixture
	for head != "." && !strings.EqualFold(head, name) {
		head = path.Dir(head)
	}
	return head != "."
}

// severities are Biome's levels that name a severity.
var severities = map[string]wire.Severity{"error": wire.SeverityError, "warn": wire.SeverityWarning, "info": wire.SeverityInfo}

// Entries is one entry for each rule `rage` lists as on, with the level and options the config files set for it, and
// one for each rule they switch off. A rule a preset alone switches on has no severity: Biome prints none.
func (Biome) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	if err := source(req.Target); err != nil {
		return wire.EntriesResponse{}, err
	}
	c, err := gather(req.Gathered)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	if len(c.missing) > 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config's file %s was not read", c.missing[0])
	}
	// A rule that is on for some files only is not held: Biome says nothing of which files it lints.
	if !c.off && c.narrow != "" {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config's %s may leave files out, so no rule is told as on", c.narrow)
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "no run of Biome in what was gathered")
	}
	if run.Exit == nil || *run.Exit != 0 || run.Stdout == nil || (run.Cut != nil && *run.Cut) {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "Biome did not report its rules: %s", said(run, req.Scratch))
	}
	enabled, off, err := rage(run.Stdout.Text(), req.Scratch)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	for _, l := range languages {
		// Biome lists its rules with no language, so which of them are the switched-off one's is not known.
		if !c.off && (c.langOff[l.name] || off == l.name) {
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "Biome lints no %s under this config, and it does not say which rules are that language's", l.name)
		}
	}
	entries := map[string]wire.Entry{}
	if !c.off {
		for _, key := range enabled {
			group, _, _ := strings.Cut(key, "/")
			entries[key] = wire.Entry{Key: key, On: true, Severity: severities[c.groups[group]]}
		}
	}
	for key, s := range c.rules {
		e, on := entries[key]
		switch {
		case s.level == "off" && on:
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config sets %s to off and Biome lists it as on", key)
		case s.level == "off" || c.off:
			e = wire.Entry{Key: key}
		case !on:
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config sets %s to %q and Biome does not list it as on", key, s.level)
		default:
			severity, known := severities[s.level]
			if !known && s.level != "on" && s.level != "" {
				return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the level %q of %s is not one of Biome's", s.level, key)
			}
			if known {
				e.Severity = severity
			}
			e.Options = wire.Value(s.options)
		}
		entries[key] = e
	}
	for key, e := range entries {
		group, _, _ := strings.Cut(key, "/")
		if _, own := c.rules[key]; !own && e.On && c.groups[group] == "off" {
			return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the config sets the group %s to off and Biome lists %s as on", group, key)
		}
	}
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, key := range slices.Sorted(maps.Keys(entries)) {
		out.Entries = append(out.Entries, entries[key])
	}
	return out, nil
}

// rage is the list under "Enabled rules:" of `rage --linter`, which exits 0 also for a config it could not load, and
// the name of a language it says is switched off.
func rage(text, dir string) (rules []string, off string, err error) {
	lines := strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n")
	loaded := slices.ContainsFunc(lines, func(l string) bool {
		rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Status:")
		status := strings.TrimSpace(rest)
		return ok && (status == "Loaded successfully." || status == "Loaded with warnings.")
	})
	if !loaded {
		why := "it names no status"
		for _, l := range lines {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(l), "Error:"); ok {
				why = scratch.Text(strings.TrimSpace(rest), dir)
				break
			}
		}
		return nil, "", plugin.Unreadablef("/have", "Biome did not load the config: %s", why)
	}
	start := slices.IndexFunc(lines, func(l string) bool { return strings.TrimSpace(l) == "Enabled rules:" })
	if start < 0 {
		return nil, "", plugin.Unreadablef("/have", "Biome listed no enabled rules")
	}
	for _, l := range lines[:start] {
		for _, lang := range languages {
			if rest, ok := strings.CutPrefix(strings.TrimSpace(l), lang.name+" enabled:"); ok && strings.TrimSpace(rest) == "false" {
				off = lang.name
			}
		}
	}
	// The list ends at a blank line or with the report: a line of another shape would hide every rule after it.
	for _, l := range lines[start+1:] {
		name := strings.TrimSpace(l)
		if name == "" {
			break
		}
		if !ruleName.MatchString(name) {
			return nil, "", plugin.Unreadablef("/have", "Biome's list of rules has a line this plugin does not read: %s", scratch.Text(name, dir))
		}
		rules = append(rules, name)
	}
	return rules, off, nil
}

// report is what `--reporter=json` prints.
type report struct {
	Summary *struct {
		Changed    int `json:"changed"`
		Unchanged  int `json:"unchanged"`
		Skipped    int `json:"skipped"`
		NotPrinted int `json:"diagnosticsNotPrinted"`
	} `json:"summary"`
	Diagnostics []struct {
		Severity string `json:"severity"`
		Message  string `json:"message"`
		Category string `json:"category"`
		Location struct {
			Path  string `json:"path"`
			Start struct {
				Line   int `json:"line"`
				Column int `json:"column"`
			} `json:"start"`
		} `json:"location"`
	} `json:"diagnostics"`
}

// Findings reads the report on stdout. Every fixture must have been linted: an ignored file is left out of the
// summary's count, and its silence would read as a clean file.
func (Biome) Findings(req wire.FindingsRequest) (wire.FindingsResponse, error) {
	c, err := gather(req.Gathered)
	if err != nil {
		return wire.FindingsResponse{}, err
	}
	for _, f := range req.Fixtures {
		if _, plain := c.included(f); !plain {
			return notRun("linter.includes holds a glob this plugin does not match, so it cannot tell that Biome linted every fixture"), nil
		}
		if why := c.unlinted(f); why != "" {
			return notRun("Biome did not lint " + f + ": " + why), nil
		}
	}
	run := lastRun(req.Have)
	if run == nil {
		return wire.FindingsResponse{}, plugin.Unreadablef("/body/have", "no run in what was gathered")
	}
	// 1 is a run with errors and a run that did not check alike: the report tells them apart.
	if run.Exit == nil || (*run.Exit != 0 && *run.Exit != 1) || run.Stdout == nil {
		return notRun("Biome did not check: " + said(run, req.Scratch)), nil
	}
	if run.Cut != nil && *run.Cut {
		return notRun("Biome's report was cut short, so it is not the whole check"), nil
	}
	var doc report
	if json.Unmarshal(run.Stdout.Raw(), &doc) != nil || doc.Summary == nil {
		return notRun("Biome printed no report: " + said(run, req.Scratch)), nil
	}
	s := doc.Summary
	if s.Changed+s.Unchanged != len(req.Fixtures) || s.Skipped != 0 || s.NotPrinted != 0 {
		return notRun(fmt.Sprintf("Biome linted %d of %d fixtures: the config may ignore one", s.Changed+s.Unchanged-s.Skipped, len(req.Fixtures))), nil
	}
	out := []wire.Finding{}
	for _, d := range doc.Diagnostics {
		p, ok := relative(d.Location.Path, req.Scratch)
		if !ok || !slices.Contains(req.Fixtures, p) {
			return notRun(fmt.Sprintf("Biome reported %s, which is not a fixture: %s", scratch.Text(d.Location.Path, req.Scratch), scratch.Text(d.Message, req.Scratch))), nil
		}
		severity := wire.SeverityError
		switch d.Severity {
		case "warning":
			severity = wire.SeverityWarning
		case "information", "info", "hint":
			severity = wire.SeverityInfo
		}
		out = append(out, wire.Finding{Key: strings.TrimPrefix(d.Category, "lint/"), Message: d.Message, Path: p,
			Line: d.Location.Start.Line, Column: d.Location.Start.Column, Severity: severity})
	}
	if *run.Exit != 0 && len(out) == 0 {
		return notRun("Biome failed and its report lists no finding: " + said(run, req.Scratch)), nil
	}
	return wire.FindingsResponse{Ran: true, Findings: out}, nil
}

// Preset writes gragas.jsonc, which the project's config extends: no preset of Biome's, and each entry's rule under its group.
func (Biome) Preset(req wire.PresetRequest) (wire.PresetResponse, error) {
	if strings.ContainsAny(req.Mark, "\r\n\u2028\u2029") {
		return wire.PresetResponse{}, plugin.Refusedf("/body/mark", "the mark is one line")
	}
	rules := map[string]any{"preset": "none"}
	seen := map[string]bool{}
	for i, e := range req.Entries {
		at := fmt.Sprintf("/entries/%d", i)
		if err := source(e.Target); err != nil {
			return wire.PresetResponse{}, err
		}
		if !ruleName.MatchString(e.Key) {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is not a rule as group/name", e.Key)
		}
		if seen[e.Key] {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "the rule %q is set twice", e.Key)
		}
		seen[e.Key] = true
		if len(e.Value) > 0 && string(e.Value) != "true" {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/value", "a Biome rule takes options and no value")
		}
		level := "off"
		if !e.Off {
			switch e.Severity {
			case "":
				level = "on"
			case wire.SeverityError:
				level = "error"
			case wire.SeverityWarning:
				level = "warn"
			case wire.SeverityInfo:
				level = "info"
			default:
				return wire.PresetResponse{}, plugin.Refusedf(at+"/severity", "Biome has no severity %q", e.Severity)
			}
		}
		group, rule, _ := strings.Cut(e.Key, "/")
		if rules[group] == nil {
			rules[group] = map[string]any{}
		}
		in, ok := rules[group].(map[string]any)
		if !ok {
			return wire.PresetResponse{}, plugin.Refusedf(at+"/key", "%q is no group of Biome's", group)
		}
		if e.Off || len(e.Options) == 0 {
			in[rule] = level
		} else {
			in[rule] = map[string]any{"level": level, "options": json.RawMessage(e.Options)}
		}
	}
	body, err := json.MarshalIndent(map[string]any{"linter": map[string]any{"rules": rules}}, "", "  ")
	if err != nil {
		return wire.PresetResponse{}, plugin.Refusedf("/entries", "an entry's options are no JSON: %v", err)
	}
	head := ""
	if req.Mark != "" {
		head = "// " + req.Mark + "\n"
	}
	return wire.PresetResponse{Files: []wire.PresetFile{{Path: presetName, Text: head + string(body) + "\n"}}}, nil
}

func notRun(why string) wire.FindingsResponse {
	return wire.FindingsResponse{Ran: false, Why: why, Findings: []wire.Finding{}}
}

// said is how a run ended: its exit code and the first line it wrote to stderr.
func said(run *wire.Result, dir string) string {
	why := "no exit code"
	if run.Exit != nil {
		why = fmt.Sprintf("exit %d", *run.Exit)
	}
	if run.Stderr != nil {
		if line, _, _ := strings.Cut(strings.TrimSpace(run.Stderr.Text()), "\n"); line != "" {
			why += ": " + scratch.Text(line, dir)
		}
	}
	return why
}

// relative is a reported path relative to the scratch folder, and false for one that leaves it.
func relative(file, dir string) (string, bool) {
	f := strings.ReplaceAll(file, `\`, "/")
	d := strings.TrimRight(strings.ReplaceAll(dir, `\`, "/"), "/")
	if rest, ok := strings.CutPrefix(f, d+"/"); ok && d != "" {
		f = rest
	}
	f = path.Clean(f)
	return f, !path.IsAbs(f) && f != "." && f != ".." && !strings.HasPrefix(f, "../")
}

func lastRun(have []wire.Result) *wire.Result {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind == wire.KindRun {
			return &have[i]
		}
	}
	return nil
}
