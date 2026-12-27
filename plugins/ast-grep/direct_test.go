package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestARuleMadeFromItsEntryIsTheSDKs: where build makes a rule's JSON itself, it is the bytes the SDK's YAML reads as.
func TestARuleMadeFromItsEntryIsTheSDKs(t *testing.T) {
	sdk, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	m := merger{ranksNothing{sdk}}
	texts := []string{"", " ", "a", "a b", "a  b", " a", "a ", "- a", "a: b", "a #b", "#a", "{a}", "[a]", "&a", "*a", "!a", "|a", ">a", "%a", "@a", "`a", "'a", `"a`, `a\b`,
		"true", "True", "TRUE", "false", "null", "Null", "NULL", "~", "yes", "no", "on", "off", "y", "n", "Y", "N", "nan", "inf", "-inf", "<<", "=", "-", "?", ":", ",", "+1", "-1", "_1", "__", "_", "/1", "/", "a-b", "a.b", "a/b", "e1", "x0", "1", "01", "1.5", "1e5", "0x1F", "0o7", "0b1", "1_000", "1:30", "2001-01-01", "2 of 3", "1st", ".5", ".inf", ".nan", "._1",
		"$A == $B", "console.log($$$)", "^[A-Z]+$", "a\nb", "a\r\nb", "a\tb", "\x00\x01\x08\x0c\x1f\x7f", "\u0085\u009f\u00a0\u2028\u2029\ufeff\ufffd\uffff", "é", "😀", "<a href=x>&</a>", "a\n---\nb", "...", "---", strings.Repeat("long ", 400)}
	values := []any{nil, true, false, 0, -5, int64(123456789012345678), []any{}, map[string]any{}, []any{[]any{}, []any{"a", 1, nil}}, map[string]any{"b": 1, "a": map[string]any{"B": "c", "A": []any{}}, "Z": nil, "_": true}}
	for _, s := range texts {
		values = append(values, s, []any{s}, map[string]any{"pattern": s})
		if s != "" && len(s) <= maxKey {
			values = append(values, map[string]any{s: "v"})
		}
	}
	raw := func(v any) json.RawMessage {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	var entries []wire.PresetEntry
	for _, v := range values {
		e := wire.PresetEntry{Key: "a-rule", Target: "source", Severity: wire.SeverityError, Value: raw(v), Rules: []string{"A-1"}}
		entries = append(entries, e)
		e.Value = raw(map[string]any{"kind": "x"})
		e.Options = raw(map[string]any{"message": v, "language": "go"})
		entries = append(entries, e)
	}
	for _, severity := range []wire.Severity{"", wire.SeverityError, wire.SeverityWarning, "info"} {
		for _, trial := range []bool{false, true} {
			entries = append(entries, wire.PresetEntry{Key: "a-rule", Target: "source", Severity: severity, Trial: trial, Value: raw("v"), Rules: []string{"A-1"}})
		}
	}
	entries = append(entries,
		wire.PresetEntry{Key: "a-rule", Target: "source", Off: true, Rules: []string{"A-1"}},
		wire.PresetEntry{Key: "a-rule", Target: "source", Rules: []string{"A-1"}, Options: raw(nil)},
		wire.PresetEntry{Key: "true", Target: "source", Rules: []string{"A-1"}})
	taken := 0
	for _, e := range entries {
		doc, ok := direct(e)
		if !ok {
			continue
		}
		taken++
		_, docs, notDone, err := m.readBack("0.51.0", "gragas:preset", []wire.BuildEntry{{PresetEntry: e}})
		if err != nil || len(docs) != 1 || len(notDone) != 0 {
			t.Errorf("%s %s: the SDK gives %d documents, %v, %v", e.Value, e.Options, len(docs), notDone, err)
			continue
		}
		if string(docs[0]) != string(doc) {
			t.Errorf("%s %s:\nmade %s\nSDK  %s", e.Value, e.Options, doc, docs[0])
		}
	}
	if taken < len(entries)*3/4 {
		t.Errorf("%d of %d entries were made from the entry, so little is proved", taken, len(entries))
	}
	t.Logf("%d of %d", taken, len(entries))
}

// TestAFileWithRulesOfBothWaysIsTheSDKs: rules made from their entries and rules the SDK is left to write stand in one
// file as the SDK writes them all, with what it says of them, and a refusal is the one it gives of them all.
func TestAFileWithRulesOfBothWaysIsTheSDKs(t *testing.T) {
	sdk, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	m := merger{ranksNothing{sdk}}
	entry := func(key string, change func(*wire.BuildEntry)) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Target: "source", Severity: wire.SeverityError, Value: json.RawMessage(`{"pattern":"x"}`), Rules: []string{strings.ToUpper(key) + "-1"}}}
		if change != nil {
			change(&e)
		}
		return e
	}
	mixed := []wire.BuildEntry{
		entry("m", nil),
		entry("z", func(e *wire.BuildEntry) { e.Options = json.RawMessage(`{"note":"1 of 2","weight":1.5}`) }),
		entry("b", func(e *wire.BuildEntry) { e.Target = "test" }),
		entry("y", func(e *wire.BuildEntry) { e.Options = json.RawMessage(`{"rule":"its own"}`) }),
		entry("c", func(e *wire.BuildEntry) { e.Severity = "fatal" }),
		entry("A", func(e *wire.BuildEntry) { e.Value = json.RawMessage(`"2001-01-01"`) }),
		entry("k", nil),
	}
	same := func(name string, entries []wire.BuildEntry) {
		t.Helper()
		head, docs, notDone, err := m.documents("0.51.0", "gragas:preset", entries)
		wantHead, wantDocs, wantNotDone, wantErr := m.readBack("0.51.0", "gragas:preset", entries)
		got, _ := json.Marshal([]any{head, docs, notDone})
		want, _ := json.Marshal([]any{wantHead, wantDocs, wantNotDone})
		if string(got) != string(want) {
			t.Errorf("%s:\nmade %s\nSDK  %s", name, got, want)
		}
		a, _ := json.Marshal(err)
		b, _ := json.Marshal(wantErr)
		if string(a) != string(b) || (err == nil) != (wantErr == nil) {
			t.Errorf("%s: %v, and the SDK: %v", name, err, wantErr)
		}
	}
	same("both ways", mixed)
	same("no entry", nil)
	same("an id beyond ASCII", append(mixed, entry("é", nil)))
	same("a refusal", append(mixed, entry("off", func(e *wire.BuildEntry) { e.Off = true })))
}

// TestAnEntryOfAnUnusualShapeIsAnsweredAsTheSDKAnswersIt: a repeated member, an empty member name, an off entry that
// holds more than its key, and a severity no level names.
func TestAnEntryOfAnUnusualShapeIsAnsweredAsTheSDKAnswersIt(t *testing.T) {
	sdk, err := declarative.New(adapter)
	if err != nil {
		t.Fatal(err)
	}
	m := merger{ranksNothing{sdk}}
	value, options := json.RawMessage(`{"pattern":"x"}`), json.RawMessage(`{"message":"m"}`)
	for name, e := range map[string]wire.PresetEntry{
		"a repeated member of the value":        {Severity: wire.SeverityError, Value: json.RawMessage(`{"pattern":"x","pattern":"y"}`)},
		"a repeated member below it":            {Severity: wire.SeverityError, Value: json.RawMessage(`{"all":[{"kind":"a","kind":"a"}]}`)},
		"a repeated option":                     {Severity: wire.SeverityError, Value: value, Options: json.RawMessage(`{"message":"m","message":"n"}`)},
		"an empty member name in the value":     {Severity: wire.SeverityError, Value: json.RawMessage(`{"":"x"}`)},
		"an empty member name below it":         {Severity: wire.SeverityError, Value: json.RawMessage(`{"all":[{"":1}]}`)},
		"an empty option name":                  {Severity: wire.SeverityError, Value: value, Options: json.RawMessage(`{"":"x"}`)},
		"an off entry with a value":             {Off: true, Value: value},
		"an off entry with options":             {Off: true, Options: options},
		"an off entry with a value and options": {Off: true, Value: value, Options: options},
		"an unknown severity":                   {Severity: "fatal", Value: value},
		"an unknown severity on trial":          {Severity: "fatal", Trial: true, Value: value},
		"an unknown severity on an off entry":   {Severity: "fatal", Off: true},
	} {
		e.Key, e.Target, e.Rules = "a-rule", "source", []string{"A-1"}
		entries := []wire.BuildEntry{{PresetEntry: e}}
		head, docs, notDone, err := m.documents("0.51.0", "gragas:preset", entries)
		wantHead, wantDocs, wantNotDone, wantErr := m.readBack("0.51.0", "gragas:preset", entries)
		got, _ := json.Marshal([]any{head, docs, notDone})
		want, _ := json.Marshal([]any{wantHead, wantDocs, wantNotDone})
		if string(got) != string(want) {
			t.Errorf("%s:\nmade %s\nSDK  %s", name, got, want)
		}
		if (err == nil) != (wantErr == nil) || err != nil && err.Error() != wantErr.Error() {
			t.Errorf("%s: %v, and the SDK: %v", name, err, wantErr)
		}
		_, taken := direct(e)
		t.Logf("%s: taken=%t documents=%d not_done=%d err=%v", name, taken, len(wantDocs), len(wantNotDone), wantErr)
	}
}
