package main

import (
	"strings"
	"testing"
	"time"
)

func answered(findings ...string) string {
	out := []string{}
	for _, f := range findings {
		out = append(out, `{"key":"`+f+`","path":"main.go","line":3}`)
	}
	return `{"ok":{"ran":true,"findings":[` + strings.Join(out, ",") + `]}}`
}

func sides(open, held string) (side, side) {
	return side{Response: []byte(open), Unblocked: true, Took: time.Second},
		side{Response: []byte(held), Took: time.Second}
}

func TestBehindFewerFindingsIsRed(t *testing.T) {
	open, held := sides(answered("errcheck", "unused"), answered("errcheck"))
	if got := judge("findings", open, held); got != "fewer findings behind the block: 1 of 2" {
		t.Fatalf("judge = %q", got)
	}
	open, held = sides(answered("errcheck"), answered())
	if got := judge("findings", open, held); got != "fewer findings behind the block: 0 of 1" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindBlockNotReachedIsRed(t *testing.T) {
	open, held := sides(answered("errcheck"), answered("errcheck"))
	held.Unblocked = true
	if got := judge("findings", open, held); got != "the block was not reached: the run behind it says it ran without it" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindOpenSideMustSayItRanWithoutTheBlock(t *testing.T) {
	open, held := sides(answered("errcheck"), answered("errcheck"))
	open.Unblocked = false
	if got := judge("findings", open, held); got != "no run with no block: this one did not say it ran without it (a config that is code always runs behind it), so nothing is compared" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindNoAnswerIsNamed(t *testing.T) {
	open, held := sides(answered("errcheck"), "")
	held.Failed = "go: cannot find GOROOT"
	if got := judge("findings", open, held); got != "cannot answer behind the block: go: cannot find GOROOT" {
		t.Fatalf("judge = %q", got)
	}
	open, held = sides(answered("errcheck"), `{"ok":{"ran":false,"why":"typecheck: no such file","findings":[]}}`)
	if got := judge("findings", open, held); got != "cannot answer behind the block: typecheck: no such file" {
		t.Fatalf("judge = %q", got)
	}
	open, held = sides("", answered())
	open.Failed = "exit status 3"
	if got := judge("findings", open, held); got != "does not run with no block either: exit status 3" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindFindingsRunNeedsAFindingToLose(t *testing.T) {
	open, held := sides(answered(), answered())
	if got := judge("findings", open, held); got != "no finding with no block either, so the run shows nothing" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindAnswersCompared(t *testing.T) {
	open, held := sides(answered("errcheck"), answered("unused"))
	if got := judge("findings", open, held); got != "the answers differ" {
		t.Fatalf("judge = %q", got)
	}
	open, held = sides(answered("errcheck"), "{\n \"ok\": {\"findings\":[{\"line\":3,\"key\":\"errcheck\",\"path\":\"main.go\"}], \"ran\": true}}")
	if got := judge("findings", open, held); got != "" {
		t.Fatalf("the same answer, written otherwise, judged %q", got)
	}
	open, held = sides(`{"ok":{"entries":[1]}}`, `{"ok":{"entries":[]}}`)
	if got := judge("entries", open, held); got != "the answers differ" {
		t.Fatalf("judge = %q", got)
	}
}

func TestBehindReadsWhichToolsRanWithoutTheBlock(t *testing.T) {
	for doc, want := range map[string]bool{
		`{"ran_without_block":["golangci-lint"]}`:                        true,
		"note\n{\"ran_without_block\": [\"golangci-lint\"], \"a\": 1}\n": true,
		`{"ran_without_block":["eslint"]}`:                               false,
		`{"a":1}`:                                                        false,
		`[{"a":1},{"ran_without_block":["golangci-lint"]}]`:              true,
	} {
		got, err := ranWithout([]byte(doc), "golangci-lint")
		if err != nil || got != want {
			t.Errorf("ranWithout(%q) = %v, %v, want %v", doc, got, err, want)
		}
	}
	if _, err := ranWithout([]byte("record: done\n"), "golangci-lint"); err == nil {
		t.Error("an output with no document was read as a run behind the block")
	}
}

func TestBehindManifestCopiesSayWhetherTheConfigLoadsCode(t *testing.T) {
	for _, in := range []string{`{"name":"a","config_loads_code":false}`, `{"name":"a"}`, `{"name":"a","config_loads_code":true}`} {
		for want, loads := range map[string]bool{`"config_loads_code":true`: true, `"config_loads_code":false`: false} {
			out, err := saying(loads)([]byte(in))
			if err != nil || !strings.Contains(string(out), want) {
				t.Errorf("saying(%v)(%s) = %s, %v", loads, in, out, err)
			}
		}
	}
}

func TestBehindACallWithNoUnblockedRunIsHeldToItsReleasedRecording(t *testing.T) {
	t.Parallel()
	open, held := sides(answered("a", "b"), answered("a"))
	open.Unblocked = false
	got, recording := against(open, []byte(answered("a", "b")))
	if !recording || judge("findings", got, held) != "fewer findings behind the block: 1 of 2" {
		t.Errorf("a released recording: used %t, verdict %q", recording, judge("findings", got, held))
	}
	if _, recording := against(open, nil); recording {
		t.Error("a call with no released recording was judged against one")
	}
	failed := open
	failed.Failed = "exit status 3"
	if _, recording := against(failed, []byte(answered("a"))); recording {
		t.Error("a run that failed was replaced by the released recording")
	}
}
