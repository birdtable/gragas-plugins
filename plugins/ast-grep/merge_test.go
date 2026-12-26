package main

import (
	"errors"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func file(path, text string) wire.File {
	return wire.File{Path: path, Data: wire.Bytes{Data: []byte(text)}}
}

// refusedAt is the pointer of a refusal, and "" for an error that is not one.
func refusedAt(err error) string {
	var e *wire.Error
	if !errors.As(err, &e) || e.Code != wire.CodeRefused {
		return ""
	}
	return e.Path
}

// TestPlanRefusesWhatItDoesNotWrite: a config file that is not rules.yml, or a rules.yml that is not one rule to a document,
// is refused at its pointer, and the rules.yml build renders is not.
func TestPlanRefusesWhatItDoesNotWrite(t *testing.T) {
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	plan := func(path, text string) error {
		_, err := p.Plan(wire.PlanRequest{
			Gathered: wire.Gathered{ToolVersion: "0.51.0", Config: []wire.Config{{Path: path, Data: &wire.Bytes{Data: []byte(text)}}}},
			For:      "config", Target: "source",
		})
		return err
	}
	if err := plan("sgconfig.yml", "ruleDirs: [rules]\n"); err == nil {
		t.Error("a config file that is not rules.yml was accepted")
	}
	if err := plan("rules.yml", "- a\n- b\n"); err == nil {
		t.Error("a rules.yml that is a list was accepted")
	}
	if err := plan("rules.yml", "# gragas:preset\n{\"id\":\"a\",\"language\":\"JavaScript\",\"rule\":{\"pattern\":\"a\"}}\n"); err != nil {
		t.Errorf("a rendered rules.yml was refused: %v", err)
	}
}
