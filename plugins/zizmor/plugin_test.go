package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func ran(exit int, stdout string) []wire.Result {
	cut := false
	return []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(stdout)}, Stderr: &wire.Bytes{}, Cut: &cut, Files: []wire.File{}}}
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

// TestStricterFindings: of the pedantic persona the run reports excessive-permissions alone. Risk: a rule of a book
// that starts to report what zizmor's default does not.
func TestStricterFindings(t *testing.T) {
	row := func(ident, persona string) string {
		return `{"ident":"` + ident + `","desc":"d","url":"u","ignored":false,"determinations":{"persona":"` + persona + `"},"locations":[{"symbolic":{"kind":"Primary","key":{"Local":{"given_path":"/s/a.yml"}}},"concrete":{"location":{"start_point":{"row":0,"column":0}}}}]}`
	}
	report := "[" + strings.Join([]string{row("excessive-permissions", "Pedantic"), row("template-injection", "Pedantic"), row("concurrency-limits", "Pedantic"), row("artipacked", "Regular")}, ",") + "]"
	got, err := Zizmor{}.Findings(wire.FindingsRequest{Gathered: wire.Gathered{Scratch: "/s", Have: ran(13, report)}, Fixtures: []string{"a.yml"}})
	if err != nil {
		t.Fatal(err)
	}
	var keys []string
	for _, f := range got.Findings {
		keys = append(keys, f.Key)
	}
	if !got.Ran || !slices.Equal(keys, []string{"excessive-permissions", "artipacked"}) {
		t.Fatalf("got %+v", got)
	}
}

func entriesOf(t *testing.T, config string) map[string]wire.Entry {
	t.Helper()
	got, err := Zizmor{}.Entries(wire.EntriesRequest{Gathered: wire.Gathered{Scratch: "/s", Config: conf(config), Have: ran(0, "[]")}, Target: "source"})
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]wire.Entry{}
	for _, e := range got.Entries {
		byKey[e.Key] = e
	}
	return byKey
}

// TestAuditsThatCannotReport: offline and under the default persona these audits report nothing, and forbidden-uses
// nothing until the config names what is allowed or denied. Risk: a rule read as enforced by an audit that never speaks.
func TestAuditsThatCannotReport(t *testing.T) {
	got := entriesOf(t, "rules: {}\n")
	for _, id := range []string{"impostor-commit", "known-vulnerable-actions", "ref-confusion", "stale-action-refs", "secrets-outside-env",
		"self-hosted-runner", "anonymous-definition", "concurrency-limits", "undocumented-permissions", "forbidden-uses"} {
		if got[id].On {
			t.Errorf("%s is on, and cannot report", id)
		}
	}
	if !got["artipacked"].On || !got["template-injection"].On {
		t.Error("an audit that reports is off")
	}
	for _, list := range []string{"allow", "deny"} {
		cfg := "rules:\n  forbidden-uses:\n    config:\n      " + list + ": [actions/*]\n"
		if !entriesOf(t, cfg)["forbidden-uses"].On {
			t.Errorf("forbidden-uses with %s is off", list)
		}
	}
}

// TestConfigIsInTheValue: an audit's config can switch it off in effect, so the entry's value shows it.
func TestConfigIsInTheValue(t *testing.T) {
	got := entriesOf(t, "rules:\n  unpinned-uses:\n    config:\n      policies: {\"*\": any}\n")
	if v := string(got["unpinned-uses"].Value); v != `{"ignore":[],"config":{"policies":{"*":"any"}}}` {
		t.Errorf("the value is %s", v)
	}
}
