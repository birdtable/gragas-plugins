package main

import (
	"errors"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func configs(texts ...string) []wire.Config {
	out := []wire.Config{}
	for _, text := range texts {
		out = append(out, wire.Config{Path: placedAt, Data: &wire.Bytes{Data: []byte(text)}})
	}
	return out
}

func entriesOf(c ...wire.Config) (wire.EntriesResponse, error) {
	p, err := New()
	if err != nil {
		return wire.EntriesResponse{}, err
	}
	g := plan(0).Gathered
	g.Config = c
	return p.Entries(wire.EntriesRequest{Gathered: g, Target: "source"})
}

// TestTheManifestSaysThePlacedFileCanBeRead: gragas compares the placed file with what the release builds only where
// the manifest names it as the setting's file and the plugin provides entries.
func TestTheManifestSaysThePlacedFileCanBeRead(t *testing.T) {
	m := manifest(t)
	if provides, _ := m["provides"].([]any); !slices.Contains(provides, any("entries")) {
		t.Errorf("provides %v, want entries among them", provides)
	}
	setting, _ := m["setting"].(map[string]any)
	if setting["file"] != placed {
		t.Errorf("the setting's file is %v, want %s", setting["file"], placed)
	}
}

// TestEachAnalyzerThatRunsIsAnEntry: an analyzer in on is an entry that is on, with the build and its own flags, so a
// flag or a build changed here differs from the release's.
func TestEachAnalyzerThatRunsIsAnEntry(t *testing.T) {
	got, err := entriesOf(configs(`{"build": "example.test/x/cmd/x", "on": ["vetlint", "bare"], "flags": {"vetlint.allow": "a,b"}}`)...)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.Entry{
		{Key: "bare", On: true, Severity: wire.SeverityError, Options: wire.Value(`{"build":"example.test/x/cmd/x"}`)},
		{Key: "vetlint", On: true, Severity: wire.SeverityError, Options: wire.Value(`{"build":"example.test/x/cmd/x","flags":{"allow":["a","b"]}}`)},
	}
	slices.SortFunc(got.Entries, func(a, b wire.Entry) int { return len(a.Key) - len(b.Key) })
	if !reflect.DeepEqual(got.Entries, want) {
		t.Errorf("entries are %+v, want %+v", got.Entries, want)
	}
	plain, err := entriesOf(configs(`{"on": ["vetlint"], "flags": {}}`)...)
	if err != nil || len(plain.Entries) != 1 || plain.Entries[0].Options != nil {
		t.Errorf("an analyzer with no build named and no flag has no options: %+v, %v", plain.Entries, err)
	}
}

// TestNoFileIsNoEntryAndABadFileIsNotRead: with no file no analyzer is on; a file that does not read says nothing of
// any analyzer, so it is refused and not read as empty.
func TestNoFileIsNoEntryAndABadFileIsNotRead(t *testing.T) {
	got, err := entriesOf()
	if err != nil || len(got.Entries) != 0 {
		t.Errorf("no file: %+v, %v", got.Entries, err)
	}
	for name, c := range map[string][]wire.Config{
		"an empty object": configs("{}\n"),
		"two files":       configs(`{"on": ["a"], "flags": {}}`, `{"on": ["b"], "flags": {}}`),
	} {
		var re *wire.Error
		if _, err := entriesOf(c...); !errors.As(err, &re) || re.Code != wire.CodeUnreadable {
			t.Errorf("%s: %v, want unreadable", name, err)
		}
	}
	req := plan(0)
	req.For, req.Config = wire.ForConfig, configs(`{"on": ["vetlint"], "flags": {}}`)
	if got, err := (GoVet{}).Plan(req); err != nil || !got.Final || len(got.Steps) != 0 {
		t.Errorf("a plan for the placed file is one round with no step: %+v, %v", got, err)
	}
	req.Config = configs("a", "b")
	if _, err := (GoVet{}).Plan(req); err == nil {
		t.Error("two configs were planned")
	}
}
