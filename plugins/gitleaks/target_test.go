package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestAnEntryOfAnotherTargetIsRefused(t *testing.T) {
	entry := wire.PresetEntry{Key: "some-rule", Target: "elsewhere", Severity: wire.SeverityError}
	_, err := Gitleaks{}.Build(buildOf("", []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: entry}}}}))
	if err == nil || !strings.Contains(err.Error(), "some-rule") {
		t.Errorf("an entry of another target answers %v, want a refusal naming it", err)
	}
}
