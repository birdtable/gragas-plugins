package main

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// named is the names n0 up to n-1, each with value, as the members of one object.
func named(n int, value string) string {
	members := make([]string, n)
	for i := range members {
		members[i] = fmt.Sprintf(`"n%d":%s`, i, value)
	}
	return "{" + strings.Join(members, ",") + "}"
}

// listed is a list of n texts.
func listed(n int) string { return "[" + strings.TrimSuffix(strings.Repeat(`"a",`, n), ",") + "]" }

func optioned(options string) wire.BuildEntry {
	e := entry("a/b", wire.SeverityError, "r.1")
	e.Options = wire.Value(options)
	return e
}

// TestTheRunnersOwnOptionsAreWritten: places, made, made_by and one go into the file and are read back.
func TestTheRunnersOwnOptionsAreWritten(t *testing.T) {
	for name, options := range map[string]string{
		"places: a text, a list and groups": `{"places":{"list":["a","b"],"set":{"g":["c"]},"word":"d"}}`,
		"places: none":                      `{"places":{}}`,
		"places: at the limits":             `{"places":` + named(64, listed(128)) + `}`,
		"places: as many groups as may be":  `{"places":{"set":` + named(128, `["a"]`) + `}}`,
		"made: a file and a folder":         `{"made":{"report":"out/report.json","scans":"out/scans/"}}`,
		"made_by":                           `{"made_by":"the report, from the tools' own JSON"}`,
		"one":                               `{"one":["record"],"places":{"record":"docs/record.md"}}`,
	} {
		t.Run(name, func(t *testing.T) {
			files, _ := built(t, build(pkg("", optioned(options))))
			got := string(readBack(t, files[configName])["a/b"].Options)
			var want, have any
			if err := jsonUnmarshal(options, &want); err != nil {
				t.Fatal(err)
			}
			if err := jsonUnmarshal(got, &have); err != nil || fmt.Sprint(have) != fmt.Sprint(want) {
				t.Errorf("read back %s, want %s", got, options)
			}
		})
	}
}

// TestTheRunnersOwnOptionsAreHeldToTheirForm: a wrong one is refused, and the answer names it.
func TestTheRunnersOwnOptionsAreHeldToTheirForm(t *testing.T) {
	cases := map[string]struct{ name, value string }{
		"places: a list":            {"places", `["a"]`},
		"places: null":              {"places", `null`},
		"places: too many":          {"places", named(65, `"a"`)},
		"places: a number":          {"places", `{"a":1}`},
		"places: an empty text":     {"places", `{"a":""}`},
		"places: an empty list":     {"places", `{"a":[]}`},
		"places: a long list":       {"places", `{"a":` + listed(129) + `}`},
		"places: an empty item":     {"places", `{"a":["b",""]}`},
		"places: no group":          {"places", `{"a":{}}`},
		"places: a group of a text": {"places", `{"a":{"g":"b"}}`},
		"places: too many groups":   {"places", `{"a":` + named(129, `["b"]`) + `}`},
		"made: a text":              {"made", `"out/a"`},
		"made: null":                {"made", `null`},
		"made: too many":            {"made", named(65, `"a"`)},
		"made: a list":              {"made", `{"a":["b"]}`},
		"made: an empty path":       {"made", `{"a":""}`},
		"made: from the root":       {"made", `{"a":"/etc/passwd"}`},
		"made: above the project":   {"made", `{"a":"out/../../b"}`},
		"made: a dot step":          {"made", `{"a":"./b"}`},
		"made: an empty step":       {"made", `{"a":"b//"}`},
		"made: a backslash":         {"made", `{"a":"b\\c"}`},
		"made: a drive":             {"made", `{"a":"C:b"}`},
		"made: a control character": {"made", `{"a":"b\nc"}`},
		"made: the folder of git":   {"made", `{"a":"sub/.GIT/config"}`},
		"made_by: empty":            {"made_by", `""`},
		"made_by: an object":        {"made_by", `{"a":"b"}`},
		"made_by: null":             {"made_by", `null`},
		"one: a text":               {"one", `"a"`},
		"one: null":                 {"one", `null`},
		"one: empty":                {"one", `[]`},
		"one: too many":             {"one", listed(65)},
		"one: an empty name":        {"one", `[""]`},
		"one: a number":             {"one", `[1]`},
		"rules stays the plugin's":  {"rules", `[]`},
		"level stays the plugin's":  {"level", `"info"`},
		"files stays the plugin's":  {"files", `[]`},
		"exempt stays the plugin's": {"exempt", `[]`},
		"today stays the runner's":  {"today", `"2026-01-01"`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, err := Checks{}.Build(build(pkg("", optioned(`{"`+c.name+`":`+c.value+`}`))))
			var refused *wire.Error
			if !errors.As(err, &refused) || refused.Code != wire.CodeRefused || refused.Path != "/packages/0/entries/0/options" {
				t.Fatalf("answered %v, want refused at the entry's options", err)
			}
			if !strings.Contains(refused.Message, `"`+c.name+`"`) {
				t.Errorf("%q does not name %q", refused.Message, c.name)
			}
		})
	}
}

// TestAWrongOptionNamesWhatIsWrong: the place at fault by its name, the first by name of two, and a name of one that
// places does not hold, so that no name is held to one path by nothing.
func TestAWrongOptionNamesWhatIsWrong(t *testing.T) {
	for options, says := range map[string]string{
		`{"places":{"b":1,"a":{}}}`:                     `"a"`,
		`{"places":{"d":{"g":"x"},"c":""}}`:             `"c"`,
		`{"made":{"f":"/x","e":"../y"}}`:                `"e"`,
		`{"one":["recrod"],"places":{"record":"a.md"}}`: `"recrod"`,
		`{"one":["record"]}`:                            `"record"`,
	} {
		for range 20 {
			_, err := Checks{}.Build(build(pkg("", optioned(options))))
			var refused *wire.Error
			if !errors.As(err, &refused) || !strings.Contains(refused.Message, says) {
				t.Errorf("%s: answered %v, want %s named", options, err, says)
				break
			}
		}
	}
}

// TestTwoPackagesWithOtherPlacesBuildNothing: one file holds one set of places for a check.
func TestTwoPackagesWithOtherPlacesBuildNothing(t *testing.T) {
	_, err := Checks{}.Build(build(pkg("", optioned(`{"places":{"a":"b"}}`)), pkg("web", optioned(`{"places":{"a":"c"}}`))))
	var refused *wire.Error
	if !errors.As(err, &refused) || refused.Path != "/packages/1/entries/0/options" {
		t.Errorf("answered %v, want refused at the second package's options", err)
	}
}
