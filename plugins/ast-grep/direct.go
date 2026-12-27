package main

import (
	"bytes"
	"cmp"
	"encoding/json"
	"io"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The SDK writes a rule as YAML, and build needs it as JSON to put the rule's globs on it. Writing that YAML and reading
// it back is most of a build in the interpreter a plugin runs in, so a rule's JSON is made from its entry here. It is a
// second writer beside the SDK's, so it takes only what it is sure comes to the same bytes (direct_test.go holds it to
// the SDK's): an entry it is unsure of is written by the SDK and read back.

// documents is the built file of entries, one to an id: its mark line, each rule's document as JSON in the order of the
// ids, and what the SDK did not write.
func (m merger) documents(toolVersion, mark string, entries []wire.BuildEntry) (string, []json.RawMessage, []wire.NotDone, error) {
	// An id beyond ASCII may sort apart from its bytes, so the SDK orders the file.
	if slices.ContainsFunc(entries, func(e wire.BuildEntry) bool { return !ascii(e.Key) }) {
		return m.readBack(toolVersion, mark, entries)
	}
	head, _, _, err := m.readBack(toolVersion, mark, nil)
	if err != nil {
		return "", nil, nil, err
	}
	byKey := map[string]json.RawMessage{}
	var notDone []wire.NotDone
	for _, e := range entries {
		if doc, ok := direct(e.PresetEntry); ok {
			byKey[e.Key] = doc
			continue
		}
		_, one, missed, err := m.readBack(toolVersion, mark, []wire.BuildEntry{e})
		if err != nil {
			// a refusal is the one the SDK gives of them all, which says where the entry stands
			return m.readBack(toolVersion, mark, entries)
		}
		notDone = append(notDone, missed...)
		if len(one) == 1 {
			byKey[e.Key] = one[0]
		}
	}
	// the SDK's order
	slices.SortStableFunc(notDone, func(a, b wire.NotDone) int {
		return cmp.Or(strings.Compare(a.Rule, b.Rule), strings.Compare(a.Why, b.Why))
	})
	docs := []json.RawMessage{}
	for _, k := range slices.Sorted(maps.Keys(byKey)) {
		docs = append(docs, byKey[k])
	}
	return head, docs, notDone, nil
}

// readBack is documents by the SDK: the YAML it writes, read again.
func (m merger) readBack(toolVersion, mark string, entries []wire.BuildEntry) (string, []json.RawMessage, []wire.NotDone, error) {
	resp, err := m.written(toolVersion, mark, entries)
	if err != nil {
		return "", nil, nil, err
	}
	text := resp.Files[0].Text
	head, read, ok := jsonDocuments(text)
	if !ok {
		if head, read, err = readDocuments(text); err != nil {
			return "", nil, nil, err
		}
	}
	var doc struct {
		Rules []json.RawMessage `json:"rules"`
	}
	if err := json.Unmarshal(read, &doc); err != nil {
		return "", nil, nil, err
	}
	return head, doc.Rules, resp.NotDone, nil
}

// direct is the document of an entry's rule, or false where the SDK is to write it: an entry it refuses or says
// something of, and one holding what YAML might not give back as it was.
func direct(e wire.PresetEntry) (json.RawMessage, bool) {
	level, ok := word(e)
	if !ok || e.Target != wire.Target("source") {
		return nil, false
	}
	value, ok := decoded(e.Value)
	if !ok {
		return nil, false
	}
	var options map[string]any
	if len(e.Options) > 0 {
		o, ok := decoded(e.Options)
		if !ok {
			return nil, false
		}
		if options, ok = o.(map[string]any); !ok && o != nil {
			return nil, false
		}
	}
	var b bytes.Buffer
	b.WriteString(`{"id":`)
	if !writeValue(&b, e.Key, 0) {
		return nil, false
	}
	if value != nil {
		b.WriteString(`,"rule":`)
		if !writeValue(&b, value, 0) {
			return nil, false
		}
	}
	for _, name := range slices.Sorted(maps.Keys(options)) {
		// an option by one of these names would stand where the entry's own part does
		if name == "id" || name == "rule" || name == "severity" {
			return nil, false
		}
		b.WriteString(",")
		if !writeMember(&b, name, options[name], 0) {
			return nil, false
		}
	}
	if level != "" {
		b.WriteString(`,"severity":"` + level + `"`)
	}
	b.WriteString("}")
	return b.Bytes(), true
}

// word is the severity the SDK writes for an entry by adapter.yaml's levels, "" for none.
func word(e wire.PresetEntry) (string, bool) {
	switch {
	case e.Off:
		return "off", e.Severity == ""
	case e.Trial:
		return "warning", true
	case e.Severity == "":
		return "", true
	case e.Severity == wire.SeverityError:
		return "error", true
	case e.Severity == wire.SeverityWarning:
		return "warning", true
	case e.Severity == wire.Severity("info"):
		return "hint", true
	}
	return "", false
}

// decoded is one JSON value with its numbers as written; an absent one is nil.
func decoded(raw json.RawMessage) (any, bool) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, true
	}
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) != nil {
		return nil, false
	}
	_, err := d.Token()
	return v, err == io.EOF
}

// writeValue writes v as nodeJSON writes what the SDK's YAML of it reads as. It refuses a number that is no plain
// integer, a text that opens as a number or a date may, and deep nesting.
func writeValue(b *bytes.Buffer, v any, depth int) bool {
	switch x := v.(type) {
	case nil, bool:
	case json.Number:
		s := x.String()
		if len(s) > maxDigits || s == "-0" || strings.ContainsAny(s, ".eE") {
			return false
		}
		b.WriteString(s)
		return true
	case string:
		if x != "" && (x[0] == '.' || x[0] >= '0' && x[0] <= '9') {
			return false
		}
	case []any:
		if depth >= maxDepth {
			return false
		}
		b.WriteString("[")
		for i, e := range x {
			if i > 0 {
				b.WriteString(",")
			}
			if !writeValue(b, e, depth+1) {
				return false
			}
		}
		b.WriteString("]")
		return true
	case map[string]any:
		if depth >= maxDepth {
			return false
		}
		b.WriteString("{")
		for i, name := range slices.Sorted(maps.Keys(x)) {
			if i > 0 {
				b.WriteString(",")
			}
			if !writeMember(b, name, x[name], depth) {
				return false
			}
		}
		b.WriteString("}")
		return true
	default:
		return false
	}
	out, err := json.Marshal(v)
	b.Write(out)
	return err == nil
}

// writeMember writes one member of an object. The SDK orders names as UTF-16 does, which is the order of their bytes
// for ASCII alone.
func writeMember(b *bytes.Buffer, name string, v any, depth int) bool {
	if !ascii(name) || len(name) > maxKey || name == "<<" || !writeValue(b, name, depth) {
		return false
	}
	b.WriteString(":")
	return writeValue(b, v, depth+1)
}

func ascii(s string) bool {
	return strings.IndexFunc(s, func(r rune) bool { return r >= utf8.RuneSelf }) < 0
}
