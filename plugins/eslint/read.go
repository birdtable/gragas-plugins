package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// probes are the files a config read prints the config for, one print each and in this order: empty files the plan
// places in the scratch folder. ESLint prints only what applies to the file it is given, so the JavaScript one shows
// the rules for JavaScript and the TypeScript one the rules that need types. A config scoped to other paths prints none
// of those entries.
var probes = []string{"probe.js", "probe.ts"}

// printSteps is the plan of a config read: the SDK's one print, once a probed file, in as many rounds as they take.
func (e Eslint) printSteps(req wire.PlanRequest) (wire.PlanResponse, error) {
	var out wire.PlanResponse
	if err := refuseTooManyFolders(req.Config); err != nil {
		return out, err
	}
	round := req.Round
	in, err := sourcesOf(req.Config, req.Have)
	if err != nil {
		return out, err
	}
	held := printsHeld(req.Config, in)
	if len(in.asks) > 0 {
		if n := len(probed(req.Config)); n > held {
			why := ""
			if len(in.levels) > 1 {
				why = fmt.Sprintf(": the files are a chain of %d, each imported by the one before, which leaves fewer prints, so name fewer folders under files and ignores, or import each file from the config itself", len(in.levels))
			}
			return out, plugin.Refusedf("/config/0/data/text", "the config asks for %d prints beside the %d files it takes in, and a read holds %d then%s", n, len(in.asks), held, why)
		}
	}
	files := readingOf(req.Config, in, held).issued
	// with nothing to read every round holds prints alone, and otherwise the results say how many are done
	done := round * stepsInARound
	if len(in.asks) > 0 {
		done = 0
		for _, r := range req.Have {
			if r.Kind == wire.KindRun {
				done++
			}
		}
	}
	for _, glob := range in.pending {
		out.Steps = append(out.Steps, wire.Step{Read: &wire.Read{Glob: glob}})
	}
	// what a file just asked for imports is not known yet, so a round that asks for one prints nothing; the first round
	// of a config with more prints than a round holds, and the last round, print all the same
	room := stepsInARound - len(in.pending)
	if len(in.pending) > 0 && round < rounds-1 && (round > 0 || readsAlone(req.Config)) {
		room = 0
	}
	to := min(done+room, len(files))
	for _, probe := range files[min(done, to):to] {
		req.Fixtures, req.Round, req.Have = []string{probe}, 0, []wire.Result{}
		resp, err := e.Plugin.Plan(req)
		if err != nil {
			return resp, err
		}
		for _, s := range resp.Steps {
			if s.Run != nil {
				s.Run.Level = wire.LevelIsolated
				s.Run.Place = []wire.File{{Path: probe, Data: wire.Bytes{Data: []byte{}}}}
			}
		}
		out.Steps = append(out.Steps, resp.Steps...)
	}
	// the first round of a config that takes a file in cannot know what that file names
	out.Final = to == len(files) && (len(in.asks) == 0 || round > 0)
	// the prints look at the config and at the probe of their own alone and collect nothing
	out.Independent = !slices.ContainsFunc(out.Steps, func(s wire.Step) bool { return s.Run == nil }) && apartSteps(out.Steps)
	return out, nil
}

// apartSteps is whether no two places of the steps' files are one path or one above the other.
func apartSteps(steps []wire.Step) bool {
	placed := map[string]bool{}
	var all []string
	for _, s := range steps {
		if s.Run == nil {
			continue
		}
		for _, f := range s.Run.Place {
			name := folded(f.Path)
			if placed[name] {
				return false
			}
			placed[name] = true
			all = append(all, name)
		}
	}
	return !slices.ContainsFunc(all, func(p string) bool {
		for dir := path.Dir(p); dir != "." && dir != "/"; dir = path.Dir(dir) {
			if placed[dir] {
				return true
			}
		}
		return false
	})
}

// folded is a path as gragas compares it: each step with its ASCII letters in lower case and no dots at its end.
func folded(p string) string {
	steps := strings.Split(p, "/")
	for i, step := range steps {
		steps[i] = strings.Map(func(r rune) rune {
			if 'A' <= r && r <= 'Z' {
				return r + 'a' - 'A'
			}
			return r
		}, strings.TrimRight(step, "."))
	}
	return strings.Join(steps, "/")
}

// Entries is the declarative read of the printed rules, with the one setting the preset writes outside them. Where the
// plan's two prints are both in have they are merged: a rule of TypeScript files alone is read from the TypeScript print,
// and of any other rule the weaker of the two, so that a rule off or lower for one of the files is not hidden.
func (e Eslint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	// gragas sends no config where there is none at the repository's root, and the plan then holds no print
	if len(req.Config) == 0 {
		return wire.EntriesResponse{}, plugin.Unreadablef("/config", "there is no ESLint config at the root of the repository, "+
			"where gragas looks for it, and one in a folder below does not stand in for it: "+
			"where .gragas is at that root, add eslint.config.mjs there with the lines `gragas init` prints")
	}
	in, err := sourcesOf(req.Config, req.Have)
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	if len(in.pending) > 0 {
		if in.pending[0] == builtRead {
			return wire.EntriesResponse{}, missing(builtRead)
		}
		return wire.EntriesResponse{}, plugin.Refusedf("/config/0/data/text", "the config takes in %s, which is deeper than a read follows", in.pending[0])
	}
	held := printsHeld(req.Config, in)
	req.Have = slices.DeleteFunc(slices.Clone(req.Have), func(r wire.Result) bool { return r.Kind == wire.KindRead })
	var runs []int
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, i)
		}
	}
	read := readingOf(req.Config, in, held)
	asked := len(read.issued)
	if len(runs) < asked {
		return wire.EntriesResponse{}, plugin.Unreadablef("/have", "the read holds %d prints and asks for %d, so it is not read", len(runs), asked)
	}
	runs = read.ordered(runs[len(runs)-asked:])
	first, second := runs[0], runs[1]
	prints := printsRead{e: e, req: req, read: map[int]wire.EntriesResponse{}}
	out, err := prints.at(first)
	if err != nil {
		return out, err
	}
	ts := wire.EntriesResponse{}
	// ESLint prints the word undefined, and exits 0, for a file no config object names: a project with no TypeScript.
	if r := req.Have[second]; r.Exit == nil || *r.Exit != 0 || r.Stdout == nil || strings.TrimSpace(string(r.Stdout.Raw())) != "undefined" {
		if ts, err = prints.at(second); err != nil {
			return ts, err
		}
	}
	both, err := merged(out, ts)
	if err != nil {
		return both, err
	}
	released, err := releasesOf(req.Have)
	if err != nil {
		return both, err
	}
	if both, err = withReleases(both, released, out.Entries, ts.Entries); err != nil {
		return both, err
	}
	if len(read.root) > len(probes) {
		if both, err = withStories(prints, runs[len(probes):], both); err != nil {
			return both, err
		}
	}
	differ := map[string][]string{}
	if err := typedOtherwise(out.Entries, ts.Entries, differ); err != nil {
		return both, err
	}
	scoped, err := withScope(prints, runs, read, both, differ)
	if err != nil {
		return scoped, err
	}
	config := append(slices.Clone(req.Config), in.files...)
	// what no probe answers is read from the config once, for both entries that name it
	whole := unseen(config)
	// The built file read on its own is what gragas holds a project to: what its objects leave unjudged is the release's,
	// and a project that says the same in an object of its own has to differ from it.
	if len(config) != 1 || !asBuilt(config[0]) {
		if scoped, err = withNotJudged(config, whole, scoped, differ); err != nil {
			return scoped, err
		}
	}
	out, err = withNotLookedAt(whole, scoped, read.left...)
	if err != nil {
		return out, err
	}
	// the contract has every entry say its exceptions, the ones added above too
	for n := range out.Entries {
		if out.Entries[n].Except == nil {
			out.Entries[n].Except = []wire.Except{}
		}
	}
	return out, nil
}

// printsRead is the prints of one entries call, each read once however often it is asked for: a print is a whole
// ESLint config, and reading one takes longer than anything done with it.
type printsRead struct {
	e    Eslint
	req  wire.EntriesRequest
	read map[int]wire.EntriesResponse
}

// at is what printed answers for the print at index i of have. What it answers is the caller's own, to the last byte.
func (p printsRead) at(i int) (wire.EntriesResponse, error) {
	resp, ok := p.read[i]
	if !ok {
		upTo := p.req
		upTo.Have = p.req.Have[:i+1]
		var err error
		if resp, err = p.e.printed(upTo, ""); err != nil {
			return resp, err
		}
		p.read[i] = resp
	}
	resp.Entries = copied(resp.Entries)
	return resp, nil
}

// copied is the entries with nothing in common with those given.
func copied(entries []wire.Entry) []wire.Entry {
	out := slices.Clone(entries)
	for i := range out {
		e := &out[i]
		e.Value, e.Options, e.Except = bytes.Clone(e.Value), bytes.Clone(e.Options), slices.Clone(e.Except)
		for j := range e.Except {
			x := &e.Except[j]
			x.Files, x.Outside = slices.Clone(x.Files), slices.Clone(x.Outside)
			x.Value, x.Options = bytes.Clone(x.Value), bytes.Clone(x.Options)
			if x.On != nil {
				on := *x.On
				x.On = &on
			}
		}
	}
	return out
}

// printReads counts the reads of a print, which a test holds to one a print in a compare call.
var printReads atomic.Int64

// printed is the entries of the last print in have.
func (e Eslint) printed(req wire.EntriesRequest, root string) (wire.EntriesResponse, error) {
	printReads.Add(1)
	resp, err := e.Plugin.Entries(req)
	if err != nil {
		return resp, err
	}
	if resp, err = readArgs(asValues(resp), req.Have); err != nil {
		return resp, err
	}
	if resp, err = withDirectives(resp, req.Have); err != nil {
		return resp, err
	}
	if resp, err = withReactSettings(resp, req.Have); err != nil {
		return resp, err
	}
	return resp, unrooted(resp.Entries, root)
}

// strength orders an entry: off, then warning, then error.
func strength(e wire.Entry) int {
	switch {
	case !e.On:
		return 0
	case e.Severity == wire.SeverityWarning:
		return 1
	default:
		return 2
	}
}

// merged is the entries of the JavaScript print and of the TypeScript print as one list, sorted by key. A rule the
// preset writes for TypeScript files alone is read from the TypeScript print alone.
func merged(js, ts wire.EntriesResponse) (wire.EntriesResponse, error) {
	byKey := map[string]wire.Entry{}
	for _, e := range js.Entries {
		typed, err := readsTyped(e.Key)
		if err != nil {
			return js, err
		}
		if !typed && !typeScriptAlone(e.Key) {
			byKey[e.Key] = e
		}
	}
	for _, e := range ts.Entries {
		held, ok := byKey[e.Key]
		if !ok || strength(e) < strength(held) || strength(e) == strength(held) && hasReactSettings(e) && !hasReactSettings(held) {
			byKey[e.Key] = e
		}
	}
	sameRule(byKey, js.Entries, ts.Entries)
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	for _, e := range byKey {
		out.Entries = append(out.Entries, e)
	}
	slices.SortFunc(out.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	return out, nil
}

// reactSettings is the member an @eslint-react rule's options carry the project's settings["react-x"] under. They
// change what its rules find and the preset writes none, so a rule that is on differs from the preset's by what told
// leaves of them. No option of a rule has a dot in its name.
const reactSettings = "settings.react-x"

// versionRulesReadAt is the release of @eslint-react's plugin whose rules were read for what React's version does.
const versionRulesReadAt = "5.28.8"

// versionRules are the rules of @eslint-react that, in release 5.28.8, look at nothing or at less below React 19.0.0.
var versionRules = []string{
	scopeMark + "eslint-react/no-context-provider",
	scopeMark + "eslint-react/no-forward-ref",
	scopeMark + "eslint-react/no-unstable-context-value",
	scopeMark + "eslint-react/no-use-context",
}

// plainVersion is a version written as x.y.z and nothing else, its first number held.
var plainVersion = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// told is what the rule's options carry of settings["react-x"], or nil for nothing. A version that is a plain x.y.z is
// no difference from the preset, but below 19.0.0 it stays one on the versionRules. Every other value, and every other
// member, stays one.
func told(rule string, set json.RawMessage) (json.RawMessage, error) {
	var members map[string]json.RawMessage
	if json.Unmarshal(set, &members) != nil {
		return set, nil
	}
	var version string
	if json.Unmarshal(members["version"], &version) != nil {
		return set, nil
	}
	m := plainVersion.FindStringSubmatch(version)
	if m == nil {
		return set, nil
	}
	if major, err := strconv.Atoi(m[1]); err == nil && major < 19 && slices.Contains(versionRules, rule) {
		return set, nil
	}
	delete(members, "version")
	if len(members) == 0 {
		return nil, nil
	}
	return marshal(members)
}

// hasReactSettings says whether the entry's options carry them.
func hasReactSettings(e wire.Entry) bool {
	var options map[string]json.RawMessage
	if json.Unmarshal(e.Options, &options) != nil {
		return false
	}
	_, ok := options[reactSettings]
	return ok
}

// withReactSettings adds what told leaves of the last print's settings["react-x"] to the options of each rule of
// @eslint-react that is on.
func withReactSettings(resp wire.EntriesResponse, have []wire.Result) (wire.EntriesResponse, error) {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind != wire.KindRun || have[i].Stdout == nil {
			continue
		}
		var settings map[string]json.RawMessage
		where := fmt.Sprintf("/have/%d/stdout", i)
		p, err := decoded(have[i].Stdout.Data)
		if err == nil {
			err = member(p.Settings, &settings)
		}
		if err != nil {
			return resp, plugin.Unreadablef(where, "the printed config's settings do not read: %v", err)
		}
		set := settings["react-x"]
		if set == nil || string(set) == "{}" || string(set) == "null" {
			return resp, nil
		}
		for n, e := range resp.Entries {
			if !e.On || !strings.HasPrefix(e.Key, scopeMark+"eslint-react/") {
				continue
			}
			carried, err := told(e.Key, set)
			if err != nil {
				return resp, err
			}
			if carried == nil {
				continue
			}
			options := map[string]json.RawMessage{}
			if len(e.Options) > 0 {
				if err := json.Unmarshal(e.Options, &options); err != nil {
					return resp, plugin.Unreadablef(where, "the options of %s are not an object: %v", e.Key, err)
				}
			}
			options[reactSettings] = carried
			b, err := marshal(options)
			if err != nil {
				return resp, err
			}
			resp.Entries[n].Options = wire.Value(b)
		}
		return resp, nil
	}
	return resp, nil
}
