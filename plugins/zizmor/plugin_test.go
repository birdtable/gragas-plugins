package main

import (
	"slices"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func ran(exit int, stdout string) []wire.Result {
	cut := false
	return []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{}, Cut: &cut}}
}

func conf(text string) []wire.Config {
	return []wire.Config{{Path: placedName, Data: &wire.Bytes{Data: []byte(text)}}}
}

func TestAuditsAreSorted(t *testing.T) {
	if !slices.IsSorted(audits) || len(audits) != 41 {
		t.Fatalf("want 41 sorted audits, got %d", len(audits))
	}
}

func TestEntries(t *testing.T) {
	cfg := conf("rules:\n  artipacked:\n    disable: true\n  unpinned-uses:\n    remap: {severity: low}\n    ignore: [ci.yml:3]\n")
	got, err := Zizmor{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Scratch: "/s", Config: cfg, Have: ran(0, "[]")}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]wire.Entry{}
	for _, e := range got.Entries {
		byKey[e.Key] = e
	}
	if byKey["artipacked"].On || byKey["unpinned-uses"].Severity != wire.SeverityWarning || string(byKey["unpinned-uses"].Value) != `{"ignore":["ci.yml:3"]}` {
		t.Fatalf("got %+v and %+v", byKey["artipacked"], byKey["unpinned-uses"])
	}
}

func TestConfigRefused(t *testing.T) {
	for _, text := range []string{"other: 1\n", "rules:\n  no-such-audit: {}\n", "rules:\n  artipacked:\n    ignore: ['a:0']\n", "rules:\n  artipacked:\n    remap: {severity: loud}\n"} {
		if _, _, err := readConfig(conf(text)); err == nil {
			t.Errorf("%q was not refused", text)
		}
	}
}

func TestFindings(t *testing.T) {
	const row = `{"ident":"artipacked","desc":"d","url":"u","ignored":false,"locations":[{"symbolic":{"kind":"Primary","key":{"Local":{"given_path":"/s/.github/workflows/a.yml"}}},"concrete":{"location":{"start_point":{"row":4,"column":2}}}}]}`
	for name, c := range map[string]struct {
		exit  int
		out   string
		ran   bool
		count int
	}{
		"planted": {13, "[" + row + "]", true, 1},
		"clean":   {0, "[]", true, 0},
		"failure": {1, "", false, 0},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Zizmor{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/s", Have: ran(c.exit, c.out)}, Fixtures: []string{".github/workflows/a.yml"}})
			if err != nil {
				t.Fatal(err)
			}
			if got.Ran != c.ran || len(got.Findings) != c.count {
				t.Fatalf("got %+v", got)
			}
			if c.count == 1 && (got.Findings[0].Line != 5 || got.Findings[0].Column != 3) {
				t.Fatalf("got %+v", got.Findings[0])
			}
		})
	}
}
