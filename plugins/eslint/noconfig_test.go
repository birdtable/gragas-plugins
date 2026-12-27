package main

import (
	"encoding/json"
	"strings"
	"testing"
)

// TestNoConfigIsSaid: a config read of a project with no ESLint config at the root of its repository is asked with an
// empty config. The answer is an error that says what is missing and what to do about it, never an empty answer that
// reads as judged.
func TestNoConfigIsSaid(t *testing.T) {
	out := answer(t, caseRequest(t, "111-entries"))
	var resp struct {
		Ok    json.RawMessage
		Error struct{ Code, Message, Path string }
	}
	if err := json.Unmarshal(out, &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Ok != nil || resp.Error.Code != "unreadable" || resp.Error.Path != "/config" {
		t.Fatalf("an empty config is not answered unreadable at /config: %s", out)
	}
	for _, says := range []string{"no ESLint config at the root of the repository", "where .gragas is at that root", "eslint.config.mjs", "`gragas init`"} {
		if !strings.Contains(resp.Error.Message, says) {
			t.Errorf("the message does not say %q: %s", says, resp.Error.Message)
		}
	}
}
