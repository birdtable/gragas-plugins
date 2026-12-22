package main

import (
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// probes are the files a config read prints the config for, one print each and in this order: empty files the plan
// places in the scratch folder. ESLint prints only what applies to the file it is given, so the JavaScript one shows
// the rules for JavaScript and the TypeScript one the rules that need types. A config scoped to other paths prints none
// of those entries.
var probes = []string{"probe.js", "probe.ts"}

// printSteps is the plan of a config read: the SDK's one print, once a probe.
func (e Eslint) printSteps(req wire.PlanRequest) (wire.PlanResponse, error) {
	var out wire.PlanResponse
	for _, probe := range probes {
		req.Fixtures = []string{probe}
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
		out.Steps, out.Final = append(out.Steps, resp.Steps...), resp.Final
	}
	return out, nil
}

// Entries is the declarative read of the printed rules, with the one setting the preset writes outside them. Where the
// plan's two prints are both in have they are merged: a rule of TypeScript files alone is read from the TypeScript print,
// and of any other rule the weaker of the two, so that a rule off or lower for one of the files is not hidden.
func (e Eslint) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	var runs []int
	for i, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, i)
		}
	}
	if len(runs) < len(probes) {
		return e.printed(req)
	}
	first, second := runs[len(runs)-2], runs[len(runs)-1]
	js := req
	js.Have = req.Have[:first+1]
	out, err := e.printed(js)
	if err != nil {
		return out, err
	}
	ts := wire.EntriesResponse{}
	// ESLint prints the word undefined, and exits 0, for a file no config object names: a project with no TypeScript.
	if r := req.Have[second]; r.Exit == nil || *r.Exit != 0 || r.Stdout == nil || strings.TrimSpace(string(r.Stdout.Raw())) != "undefined" {
		both := req
		both.Have = req.Have[:second+1]
		if ts, err = e.printed(both); err != nil {
			return ts, err
		}
	}
	return merged(out, ts)
}

// printed is the entries of the last print in have.
func (e Eslint) printed(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	resp, err := e.Plugin.Entries(req)
	if err != nil {
		return resp, err
	}
	if resp, err = readArgs(asValues(resp), req.Have); err != nil {
		return resp, err
	}
	return withDirectives(resp, req.Have)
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
		typed, err := needsTypes(e.Key)
		if err != nil {
			return js, err
		}
		if !typed && !typeScriptAlone(e.Key) {
			byKey[e.Key] = e
		}
	}
	for _, e := range ts.Entries {
		if held, ok := byKey[e.Key]; !ok || strength(e) < strength(held) {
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
