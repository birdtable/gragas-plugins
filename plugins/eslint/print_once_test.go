package main

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A print already read answers as it did the first time, whatever was done with what was handed out.
func TestAPrintReadOnceAnswersTheSame(t *testing.T) {
	entries := func() []wire.Entry {
		on := true
		return []wire.Entry{
			{Key: "a", Value: wire.Value(`1`), Options: wire.Value(`[2]`), Except: []wire.Except{{
				Files: []string{"f"}, Outside: []string{"o"}, On: &on, Value: wire.Value(`3`), Options: wire.Value(`4`),
			}}},
			{Key: "b", Except: []wire.Except{}},
		}
	}
	prints := printsRead{read: map[int]wire.EntriesResponse{0: {Entries: entries()}}}
	first, err := prints.at(0)
	if err != nil {
		t.Fatal(err)
	}
	e := &first.Entries[0]
	e.Value[0], e.Options[0] = 'x', 'x'
	x := &e.Except[0]
	x.Files[0], x.Outside[0], *x.On, x.Value[0], x.Options[0] = "z", "z", false, 'x', 'x'
	e.Except[0].At = "z"
	first.Entries[1] = wire.Entry{Key: "z"}
	again, err := prints.at(0)
	if err != nil {
		t.Fatal(err)
	}
	if want := entries(); !reflect.DeepEqual(again.Entries, want) {
		t.Errorf("the second read gave %+v, not %+v", again.Entries, want)
	}
}
