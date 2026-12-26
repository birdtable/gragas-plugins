package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheAnswerHoldsTheBooksSettings: with every linter bound that the settings.yml of case 23-build configures, each of its
// linters.settings blocks stands in the answer as it is written there.
func TestTheAnswerHoldsTheBooksSettings(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "23-build", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var req struct {
		Body wire.BuildRequest
	}
	if err := json.Unmarshal(data, &req); err != nil {
		t.Fatal(err)
	}
	settings := string(req.Body.Inputs[0].Data.Raw())
	want := blocksOf(t, settings)
	if len(want) == 0 {
		t.Fatal("the case's settings.yml configures no linter")
	}
	r, err := presetWith(t, settings, slices.Sorted(maps.Keys(want))...)
	if err != nil {
		t.Fatal(err)
	}
	if got := blocksOf(t, r.Files[0].Text); !reflect.DeepEqual(got, want) {
		t.Errorf("linters.settings\n%v\nwant\n%v", got, want)
	}
}

func blocksOf(t *testing.T, doc string) map[string]any {
	t.Helper()
	text, err := yamlJSON([]byte(doc))
	if err != nil {
		t.Fatal(err)
	}
	var v struct {
		Linters struct{ Settings map[string]any }
	}
	if err := json.Unmarshal(text, &v); err != nil {
		t.Fatal(err)
	}
	return v.Linters.Settings
}
