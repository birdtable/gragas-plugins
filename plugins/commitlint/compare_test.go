package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestCompareSaysAConfigIsNotSeen: each config of the project's own is unseen, never held and never unread.
func TestCompareSaysAConfigIsNotSeen(t *testing.T) {
	file := func(path, text string) wire.File { return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}} }
	got, err := Commitlint{}.Compare(wire.CompareRequest{Own: []wire.File{
		file(".commitlintrc.json", `{"rules":{"body-empty":[0]}}`),
		file("package.json", `{"name":"x"}`),
		file("sub/package.json", `{"commitlint":{}}`),
	}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Unseen) != 2 || got.Unseen[0].File != ".commitlintrc.json" || got.Unseen[1].File != "sub/package.json" ||
		len(got.Lines) != 0 || len(got.Unread) != 0 || len(got.Missing) != 0 {
		t.Errorf("%+v", got)
	}
}
