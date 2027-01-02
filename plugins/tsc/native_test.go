package main

import (
	"encoding/json"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestAPresetOf7RefusesWhatItRemoved holds a build for 7 to refuse an option its compiler takes no longer, and one for 6
// to write it. Risk: a built file that turns the project's whole run red.
func TestAPresetOf7RefusesWhatItRemoved(t *testing.T) {
	entries := []wire.PresetEntry{{Key: "baseUrl", Value: json.RawMessage(`"."`)}}
	if err := refuseUnknownOptions("6.0.3", entries); err != nil {
		t.Error(err)
	}
	refusal(t, refuseUnknownOptions("7.0.2", entries), "/entries/0/key")
	for _, key := range gone {
		if !known[key] {
			t.Errorf("%s is no option of the list", key)
		}
	}
}

// TestANullUnsetsABaseIn7 holds the key a null stands over, which 6 reads from the base and 7 does not.
func TestANullUnsetsABaseIn7(t *testing.T) {
	for native, want := range map[bool]bool{false: true, true: false} {
		c := &chain{native: native, found: map[string][]byte{"base.json": []byte(`{"files":["a.ts"]}`)}}
		if _, _, ok := c.keyIn("tsconfig.json", []byte(`{"extends":"./base.json","files":null}`), "files", 0); ok != want {
			t.Errorf("native %v: the base's files are read: %v", native, ok)
		}
	}
}

// TestAHiddenNameIsTakenByItsDotIn7 holds *.* to take a hidden name in 6 and not in 7.
func TestAHiddenNameIsTakenByItsDotIn7(t *testing.T) {
	for native, want := range map[bool]bool{false: true, true: false} {
		if got := takesName("*.*", ".a.ts", native); got != want {
			t.Errorf("native %v: %v", native, got)
		}
		if !takesName(".*.ts", ".a.ts", native) {
			t.Errorf("native %v: a part that begins with a dot takes it", native)
		}
	}
}

// TestAConfigReadOf7WantsBothRuns holds a read that came without the check to be no read.
func TestAConfigReadOf7WantsBothRuns(t *testing.T) {
	exit := 0
	req := wire.EntriesRequest{}
	req.ToolVersion = "7.0.2"
	req.Have = []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte("{}")}}}
	if _, err := checked(req); err == nil {
		t.Error("one run was taken for the read of 7")
	}
}
