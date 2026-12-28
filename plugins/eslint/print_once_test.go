package main

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A print already read answers as it did the first time, whatever was done with the list handed out.
func TestAPrintReadOnceAnswersTheSame(t *testing.T) {
	held := map[int]wire.EntriesResponse{0: {Entries: []wire.Entry{{Key: "a"}, {Key: "b"}}}}
	prints := printsRead{read: held}
	first, err := prints.at(0)
	if err != nil {
		t.Fatal(err)
	}
	first.Entries[0] = wire.Entry{Key: "z"}
	again, err := prints.at(0)
	if err != nil {
		t.Fatal(err)
	}
	want := []wire.Entry{{Key: "a"}, {Key: "b"}}
	if !reflect.DeepEqual(again.Entries, want) {
		t.Errorf("the second read gave %v, not %v", again.Entries, want)
	}
}
