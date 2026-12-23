package main

import (
	"bytes"
	"strings"
	"testing"
)

const mark = "# gragas:preset\n"

func doc(s string) string { return mark + s + "\n" }

func nested(n int) string {
	return doc(`{"a":` + strings.Repeat("[", n) + strings.Repeat("]", n) + `}`)
}

// taken are texts read without YAML, in the shapes the rulebook's rules.yml has.
var taken = map[string]string{
	"one rule":            doc(`{"id":"a","rule":{"pattern":"a($X)"}}`),
	"no mark":             `{"id":"a"}` + "\n",
	"no last newline":     mark + `{"id":"a"}`,
	"two rules":           doc("{\"id\":\"a\"}\n---\n{\"id\":\"b\"}"),
	"a marker before":     doc("---\n{\"id\":\"a\"}"),
	"every kind of value": doc(`{"a":[true,false,null,0,7,-12,123456789012345678,""],"b":{},"c":[]}`),
	"escapes":             doc(`{"a":"<x> & y","<k>":"\b\f\n\r\t \" \\ \\/ \u0041 \u0000 \u0085 é 😀"}`),
	"an empty object":     doc("{}"),
	"words YAML knows":    doc(`{"a":"yes","b":"1e3","c":"<<","d":"null","e":"--- ..."}`),
	"as deep as is taken": nested(maxDepth - 1),
}

// left are texts left to YAML: JSON and YAML may part on them, or they are not one object to a line.
var left = map[string]string{
	"nothing":                       "",
	"the mark alone":                mark,
	"a member twice":                doc(`{"a":1,"a":2}`),
	"a member twice deep down":      doc(`{"a":[{"b":{"c":1,"c":2}}]}`),
	"a member twice by an escape":   doc(`{"a":1,"\u0061":2}`),
	"the merge key":                 doc(`{"<<":{"a":1}}`),
	"the merge key in a later rule": doc("{\"id\":\"a\"}\n---\na: &a {customLanguages: {}}\n<<: *a"),
	"an exponent":                   doc(`{"a":1e3}`),
	"a fraction":                    doc(`{"a":1.0}`),
	"minus zero":                    doc(`{"a":-0}`),
	"over 64 bits":                  doc(`{"a":123456789012345678901234567890}`),
	"a surrogate pair by escapes":   doc(`{"a":"\ud83d\ude00"}`),
	"a lone surrogate":              doc(`{"a":"\udc00"}`),
	"an escaped slash":              doc(`{"a":"\/"}`),
	"a control character":           doc("{\"a\":\"\x01\"}"),
	"a delete":                      doc("{\"a\":\"\x7f\"}"),
	"the first of the C1 set":       doc("{\"a\":\"\u0080\"}"),
	"the last of the C1 set":        doc("{\"a\":\"\u009f\"}"),
	"a raw tab in a string":         doc("{\"a\":\"\t\"}"),
	"a tab between":                 doc("{\"a\":\t1}"),
	"a space between":               doc(`{"a": 1}`),
	"a break before the colon":      doc("{\"a\"\n:1}"),
	"next line, U+0085":             doc("{\"a\":\"\u0085\"}"),
	"line separator, U+2028":        doc("{\"a\":\"\u2028\"}"),
	"paragraph separator":           doc("{\"a\":\"\u2029\"}"),
	"a byte order mark in a string": doc("{\"a\":\"\ufeff\"}"),
	"a byte order mark before":      "\ufeff" + doc(`{"a":1}`),
	"not a character, U+FFFE":       doc("{\"a\":\"\ufffe\"}"),
	"not a character, U+FFFF":       doc("{\"a\":\"\uffff\"}"),
	"not UTF-8":                     doc("{\"a\":\"\xff\"}"),
	"a surrogate, raw":              doc("{\"a\":\"\xed\xa0\x80\"}"),
	"a very long key":               doc(`{"` + strings.Repeat("k", 2000) + `":1}`),
	"deeper than is taken":          nested(maxDepth),
	"two objects on a line":         doc(`{"a":1}{"b":2}`),
	"two documents with no marker":  doc("{\"a\":1}\n{\"b\":2}"),
	"text after the object":         doc(`{"a":1} x`),
	"a comment after":               doc(`{"a":1} # c`),
	"a comment between":             doc("{\"a\":1}\n# c\n---\n{\"b\":2}"),
	"an object over two lines":      doc("{\"a\":\n1}"),
	"CR and LF":                     mark + "{\"a\":1}\r\n---\r\n{\"b\":2}\r\n",
	"a lone CR about a marker":      doc("{\"a\":1}\r---\r{\"b\":2}"),
	"a document on the marker line": doc("--- {\"a\":1}"),
	"an end of document":            doc("{\"a\":1}\n..."),
	"a directive":                   doc("%YAML 1.2\n---\n{\"a\":1}"),
	"an empty document":             doc("{\"a\":1}\n---"),
	"two markers":                   doc("{\"a\":1}\n---\n---\n{\"b\":2}"),
	"an empty line":                 doc("{\"a\":1}\n"),
	"a list":                        doc(`[1]`),
	"a string":                      doc(`"a"`),
	"a null":                        doc(`null`),
	"a number":                      doc(`1`),
	"YAML that is no JSON":          doc("id: a"),
}

// agrees fails where jsonDocuments takes a text and readDocuments, the YAML read, refuses it or gives other bytes.
func agrees(t *testing.T, text string) bool {
	t.Helper()
	head, rules, ok := jsonDocuments(text)
	if !ok {
		return false
	}
	wantHead, want, err := readDocuments(text)
	if err != nil {
		t.Errorf("%.200q: taken as JSON, and YAML refuses it: %v", text, err)
	} else if head != wantHead || !bytes.Equal(rules, want) {
		t.Errorf("%.200q: taken as %.200s, YAML reads %.200s", text, rules, want)
	}
	return true
}

// TestJSONDocumentsTakesWhatYAMLReadsTheSame: each of taken is read without YAML, to the bytes the YAML read gives.
func TestJSONDocumentsTakesWhatYAMLReadsTheSame(t *testing.T) {
	for name, text := range taken {
		t.Run(name, func(t *testing.T) {
			if !agrees(t, text) {
				t.Errorf("%.200q was not taken", text)
			}
		})
	}
}

// TestJSONDocumentsLeavesTheRestToYAML: none of left is taken, so the YAML read answers it as it did.
func TestJSONDocumentsLeavesTheRestToYAML(t *testing.T) {
	for name, text := range left {
		t.Run(name, func(t *testing.T) {
			if agrees(t, text) {
				t.Errorf("%.200q was taken", text)
			}
		})
	}
}

// FuzzJSONDocuments holds the two reads to one answer over made up texts.
func FuzzJSONDocuments(f *testing.F) {
	for _, rows := range []map[string]string{taken, left} {
		for _, text := range rows {
			f.Add(text)
		}
	}
	f.Fuzz(func(t *testing.T, text string) { agrees(t, text) })
}
