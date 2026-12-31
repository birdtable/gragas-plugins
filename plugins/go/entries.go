package main

import (
	"encoding/json"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// inEntry is what of go-analyzers.json bears on one analyzer beside its being on.
type inEntry struct {
	Build string            `json:"build,omitempty"`
	Flags map[string]string `json:"flags,omitempty"`
}

// Entries reads go-analyzers.json: an entry for each analyzer in on, with the build that runs it and its flags, so
// gragas can hold a project's file to the one the release builds. No file is no entry. A file that does not read is
// unreadable: it says nothing of any analyzer.
func (GoVet) Entries(req wire.EntriesRequest) (wire.EntriesResponse, error) {
	out := wire.EntriesResponse{Entries: []wire.Entry{}}
	if req.Target != "source" {
		return out, plugin.Unsupportedf("this plugin serves the source target, not %s", req.Target)
	}
	if err := oneConfig(req.Config); err != nil {
		return out, plugin.Unreadablef("/config/1/data", "%s", err)
	}
	if len(req.Config) == 0 {
		return out, nil
	}
	set, err := parsePlaced(string(req.Config[0].Data.Raw()))
	if err != nil {
		return out, plugin.Unreadablef("/config/0/data", "%s does not read: %s", placed, firstLine(err.Error()))
	}
	for _, name := range set.On {
		o := inEntry{Build: set.Build, Flags: map[string]string{}}
		for full, value := range set.Flags {
			if analyzer, flag, _ := strings.Cut(full, "."); analyzer == name {
				o.Flags[flag] = value
			}
		}
		entry := wire.Entry{Key: name, On: true, Severity: wire.SeverityError}
		if o.Build != "" || len(o.Flags) > 0 {
			data, err := json.Marshal(o)
			if err != nil {
				return out, plugin.Bugf("the options of %s: %s", name, err)
			}
			entry.Options = wire.Value(data)
		}
		out.Entries = append(out.Entries, entry)
	}
	return out, nil
}

// oneConfig refuses a second config: one file says what runs.
func oneConfig(config []wire.Config) error {
	if len(config) > 1 {
		return plugin.Refusedf("/config/1/data", "%s is the one file read; a second says nothing", placed)
	}
	return nil
}
