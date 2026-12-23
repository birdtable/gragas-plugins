package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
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
	if resp, err = withDirectives(resp, req.Have); err != nil {
		return resp, err
	}
	return withReactSettings(resp, req.Have)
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
// change what its rules find and the preset writes none, so each rule that is on differs from the preset's. No option
// of a rule has a dot in its name.
const reactSettings = "settings.react-x"

// hasReactSettings says whether the entry's options carry them.
func hasReactSettings(e wire.Entry) bool {
	var options map[string]json.RawMessage
	if json.Unmarshal(e.Options, &options) != nil {
		return false
	}
	_, ok := options[reactSettings]
	return ok
}

// withReactSettings adds the last print's settings["react-x"], where it holds any, to the options of each rule of
// @eslint-react that is on.
func withReactSettings(resp wire.EntriesResponse, have []wire.Result) (wire.EntriesResponse, error) {
	for i := len(have) - 1; i >= 0; i-- {
		if have[i].Kind != wire.KindRun || have[i].Stdout == nil {
			continue
		}
		var printed struct {
			Settings map[string]json.RawMessage `json:"settings"`
		}
		where := fmt.Sprintf("/have/%d/stdout", i)
		if err := json.Unmarshal(have[i].Stdout.Data, &printed); err != nil {
			return resp, plugin.Unreadablef(where, "the printed config's settings do not read: %v", err)
		}
		set := printed.Settings["react-x"]
		if set == nil || string(set) == "{}" || string(set) == "null" {
			return resp, nil
		}
		for n, e := range resp.Entries {
			if !e.On || !strings.HasPrefix(e.Key, scopeMark+"eslint-react/") {
				continue
			}
			options := map[string]json.RawMessage{}
			if len(e.Options) > 0 {
				if err := json.Unmarshal(e.Options, &options); err != nil {
					return resp, plugin.Unreadablef(where, "the options of %s are not an object: %v", e.Key, err)
				}
			}
			options[reactSettings] = set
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
