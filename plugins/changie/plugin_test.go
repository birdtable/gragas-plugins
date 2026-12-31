package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func packages(value string) []wire.BuildPackage {
	e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: dirKey, Target: "source", Severity: wire.SeverityError, Rules: []string{"supply.release.5"}}, Files: []string{}, Exempt: []string{}}
	if value != "" {
		e.Value = wire.Value(value)
	}
	return []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{e}}}
}

const unreleased = `"unreleased"`

func own(text string) []wire.File {
	return []wire.File{{Path: ".changie.yaml", Data: wire.Bytes{Data: []byte(text)}}}
}

// TestCompare: each row's lines are "<line> <theirs>".
func TestCompare(t *testing.T) {
	for name, c := range map[string]struct{ text, want string }{
		"the folder":      {"changesDir: .changes\nunreleasedDir: unreleased\n", ""},
		"a slash behind":  {"unreleasedDir: unreleased/\n", ""},
		"a dot before":    {"unreleasedDir: ./unreleased\n", ""},
		"a folder inside": {"unreleasedDir: unreleased/next\n", `1 "unreleased/next"`},
		"another folder":  {"changesDir: .changes\nunreleasedDir: next\n", `2 "next"`},
		"no folder":       {"changesDir: .changes\n", `1 ""`},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Changie{}.Compare(wire.CompareRequest{Packages: packages(unreleased), Own: own(c.text)})
			if err != nil || len(got.Unread) != 0 {
				t.Fatal(err, got.Unread)
			}
			lines := []string{}
			for _, l := range got.Lines {
				lines = append(lines, fmt.Sprintf("%d %s", l.Line, l.Theirs))
			}
			if s := strings.Join(lines, "; "); s != c.want {
				t.Errorf("got %q, want %q", s, c.want)
			}
		})
	}
}

func TestAFileThatDoesNotReadIsUnread(t *testing.T) {
	got, err := Changie{}.Compare(wire.CompareRequest{Packages: packages(unreleased), Own: own("kinds: [")})
	if err != nil || len(got.Unread) != 1 || len(got.Lines) != 0 {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestAWrongTypeSaysWhatIsWrong(t *testing.T) {
	got, err := Changie{}.Compare(wire.CompareRequest{Packages: packages(unreleased), Own: own("unreleasedDir: [a]\n")})
	if err != nil || len(got.Unread) != 1 || !strings.Contains(got.Unread[0].Why, "cannot unmarshal !!seq into string") {
		t.Fatalf("%v %+v", err, got)
	}
}

func TestNoConfigIsMissing(t *testing.T) {
	got, err := Changie{}.Compare(wire.CompareRequest{Packages: packages(unreleased), Own: []wire.File{}})
	if err != nil {
		t.Fatal(err)
	}
	rules := []string{}
	for _, m := range got.Missing {
		rules = append(rules, m.Rule)
	}
	if s, want := strings.Join(rules, " "), "supply.release.5"; s != want {
		t.Errorf("missing %q, want %q", s, want)
	}
}

func TestAnEntryWithNoValueIsNotDone(t *testing.T) {
	got, err := Changie{}.Build(wire.BuildRequest{Packages: packages("")})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.NotDone) != 1 || got.NotDone[0].What != "value" || got.Files[0].Text != header+"{}\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAValueOfAnotherKindIsRefused(t *testing.T) {
	if _, err := (Changie{}).Build(wire.BuildRequest{Packages: packages("1")}); err == nil {
		t.Error("a number was taken")
	}
}
