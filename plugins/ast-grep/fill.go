package main

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Preset writes the entries as the SDK does, but for an empty `ignores`: a list of what a rule spares, with nothing in
// it, spares nothing, so the key is left out and the rule holds everywhere.
func (m merger) Preset(r wire.PresetRequest) (wire.PresetResponse, error) {
	entries := slices.Clone(r.Entries)
	for i := range entries {
		var options map[string]json.RawMessage
		// Options that are no object are the SDK's to refuse.
		if json.Unmarshal(entries[i].Options, &options) != nil {
			continue
		}
		var ignores []json.RawMessage
		if json.Unmarshal(options["ignores"], &ignores) != nil || ignores == nil || len(ignores) > 0 {
			continue
		}
		delete(options, "ignores")
		entries[i].Options = nil
		if len(options) > 0 {
			b, err := json.Marshal(options)
			if err != nil {
				return wire.PresetResponse{}, err
			}
			entries[i].Options = b
		}
	}
	r.Entries = entries
	return m.Plugin.Preset(r)
}

// withEntries is the preset's rules, {"rules":[...]}, with each entry written as preset writes it: in the place of the
// rule of its id, or after the rules where the preset holds none.
func (m merger) withEntries(rules []byte, version string, entries []wire.PresetEntry) ([]byte, error) {
	for i, e := range entries {
		if e.Off {
			return nil, plugin.Refusedf(fmt.Sprintf("/entries/%d", i), "%s is switched off, so a project completes nothing of it", e.Key)
		}
	}
	written, err := m.Preset(wire.PresetRequest{ToolVersion: version, Entries: entries, Inputs: []wire.File{}})
	if err != nil {
		return nil, err
	}
	_, filled, err := readDocuments(written.Files[0].Text)
	if err != nil {
		return nil, plugin.Refusedf("/entries", "%v", err)
	}
	type file struct {
		Rules []json.RawMessage `json:"rules"`
	}
	var into, from file
	if err := json.Unmarshal(rules, &into); err != nil {
		return nil, plugin.Refusedf("/preset", "%v", err)
	}
	if err := json.Unmarshal(filled, &from); err != nil {
		return nil, plugin.Refusedf("/entries", "%v", err)
	}
	at := map[string]int{}
	for i, raw := range into.Rules {
		id, err := ruleID(raw)
		if err != nil {
			return nil, plugin.Refusedf("/preset", "%v", err)
		}
		at[id] = i
	}
	for _, raw := range from.Rules {
		id, err := ruleID(raw)
		if err != nil {
			return nil, plugin.Refusedf("/entries", "%v", err)
		}
		if i, ok := at[id]; ok {
			into.Rules[i] = raw
		} else {
			into.Rules = append(into.Rules, raw)
		}
	}
	return json.Marshal(into)
}
