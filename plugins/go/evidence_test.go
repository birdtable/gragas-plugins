package main

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func kaseFile(t *testing.T, name, file string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", name, file))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatal(err)
	}
}

// TestTheEntriesCasesHaveARecording: gragas wants a recording for each tool version an entries case asks for. The one
// held is go-analyzers.json as the build's golden writes it, which the plugin reads back.
func TestTheEntriesCasesHaveARecording(t *testing.T) {
	var built struct {
		Ok wire.BuildResponse `json:"ok"`
	}
	kaseFile(t, "34-build", "response.json", &built)
	for _, k := range cases() {
		req, ok := k.body.(wire.EntriesRequest)
		if !ok {
			continue
		}
		data, err := os.ReadFile(filepath.Join(bundle, "testdata", "recordings", req.ToolVersion, placed))
		if err != nil {
			t.Fatalf("case %s: %v", k.name, err)
		}
		if string(data) != built.Ok.Files[0].Text {
			t.Errorf("the recording of %s is not what the build writes: %q", req.ToolVersion, data)
		}
		if got, err := entriesOf(configs(string(data))...); err != nil || len(got.Entries) != 1 {
			t.Errorf("the recording does not read back: %+v, %v", got.Entries, err)
		}
	}
}

// TestAConfigPlanRefusesAFileThatDoesNotRead: the placed file is refused by what it holds, before any step.
func TestAConfigPlanRefusesAFileThatDoesNotRead(t *testing.T) {
	req := plan(0)
	req.For, req.Config = wire.ForConfig, configs(`{"on": ["vetlint"], "flags": {}, "extends": "x"}`)
	_, err := (GoVet{}).Plan(req)
	var re *wire.Error
	if !errors.As(err, &re) || re.Code != wire.CodeRefused || re.Path != "/config/0/data" {
		t.Errorf("the file was not refused at its data: %v", err)
	}
}

// TestAFileSentWithoutItsDataIsUnreadable: a file over 1 MiB comes without its data. It is there and may turn any
// analyzer on, so it is not answered as no file.
func TestAFileSentWithoutItsDataIsUnreadable(t *testing.T) {
	_, err := entriesOf(wire.Config{Path: placedAt})
	var re *wire.Error
	if !errors.As(err, &re) || re.Code != wire.CodeUnreadable || re.Path != "/config/0/data" {
		t.Errorf("a file with no data was not unreadable: %v", err)
	}
}
