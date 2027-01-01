package main

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheSavedBuild is two packages, one below the other, with a level, a changed value, a left-out rule, an entry of
// some files with an exemption and an option the inner package lacks (testdata/bindings, rule ids made up).
func TestTheSavedBuild(t *testing.T) {
	p, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	var req wire.BuildRequest
	saved := func(name string, into any) {
		data, err := os.ReadFile("5.0.2/testdata/bindings/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	saved("request.json", &req)
	res, err := Tsc{p}.Build(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	var got, want any
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	saved("response.json", &want)
	if !reflect.DeepEqual(got, want) {
		out, _ := json.MarshalIndent(got, "", "  ")
		t.Errorf("the build is not testdata/bindings/response.json:\n%s", out)
	}
}
