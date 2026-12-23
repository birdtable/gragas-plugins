package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// A preset's rules.yml is mostly one JSON object to a line, and the YAML parse of it is what a merge spends its time
// in. jsonDocuments reads such a text without YAML. It is a second parser in front of readDocuments, so it takes only
// what both read to the same bytes: anything it is unsure of it leaves to the YAML read.

const (
	// maxDepth is how deep a rule it takes may nest.
	maxDepth = 64
	// maxKey bounds a member's name as written. YAML refuses a key over 1024 characters.
	maxKey = 512
	// maxDigits keeps a number it takes inside 64 bits.
	maxDigits = 18
)

// jsonDocuments is readDocuments of a text whose every document is one JSON object on a line. ok is false for any
// other text, which says nothing of whether the text is a rule file.
func jsonDocuments(text string) (head string, rules []byte, ok bool) {
	rest := text
	for strings.HasPrefix(rest, "#") {
		line, after, _ := strings.Cut(rest, "\n")
		head, rest = head+line+"\n", after
	}
	rest = strings.TrimSuffix(strings.TrimPrefix(rest, "---\n"), "\n")
	var b bytes.Buffer
	b.WriteString(`{"rules":[`)
	for i, doc := range strings.Split(rest, "\n---\n") {
		if i > 0 {
			b.WriteString(",")
		}
		if !jsonObject(&b, doc) {
			return "", nil, false
		}
	}
	b.WriteString("]}")
	return head, b.Bytes(), true
}

// jsonObject writes doc as nodeJSON would write it, if doc is a JSON object that both readers give one value.
func jsonObject(b *bytes.Buffer, doc string) bool {
	if !strings.HasPrefix(doc, "{") || !sameCharacters(doc) {
		return false
	}
	// Compact refuses what is not one JSON value, and leaving doc as it is means no space lies between tokens.
	var compact bytes.Buffer
	if json.Compact(&compact, []byte(doc)) != nil || compact.String() != doc {
		return false
	}
	d := json.NewDecoder(strings.NewReader(doc))
	d.UseNumber()
	t, err := d.Token()
	return err == nil && jsonValue(b, d, t, 1)
}

// sameCharacters is whether doc holds only characters and escapes that YAML reads as JSON does: no control
// character, line break of YAML's own or byte order mark, no \/ and no surrogate written as an escape.
func sameCharacters(doc string) bool {
	if !utf8.ValidString(doc) {
		return false
	}
	for _, r := range doc {
		if r < 0x20 || r >= 0x7f && r <= 0x9f || r == 0x2028 || r == 0x2029 || r == 0xfeff || r == 0xfffe || r == 0xffff {
			return false
		}
	}
	for i := 0; i+1 < len(doc); i++ {
		if doc[i] != '\\' {
			continue
		}
		switch doc[i+1] {
		case '/':
			return false
		case 'u':
			// \uD800 to \uDFFF.
			if i+3 < len(doc) && (doc[i+2] == 'd' || doc[i+2] == 'D') && strings.IndexByte("89abcdefABCDEF", doc[i+3]) >= 0 {
				return false
			}
		}
		i++
	}
	return true
}

// jsonValue writes the value that t opens. It refuses a member twice, the name "<<", a long name, deep nesting and
// any number but a plain integer.
func jsonValue(b *bytes.Buffer, d *json.Decoder, t json.Token, depth int) bool {
	switch v := t.(type) {
	case json.Delim:
		return depth <= maxDepth && jsonMembers(b, d, v, depth)
	case json.Number:
		s := v.String()
		if len(s) > maxDigits || s == "-0" || strings.ContainsAny(s, ".eE") {
			return false
		}
		b.WriteString(s)
		return true
	default:
		// A string, a boolean or null, written as nodeJSON writes it.
		out, err := json.Marshal(v)
		b.Write(out)
		return err == nil
	}
}

// jsonMembers writes the object or array that open begins.
func jsonMembers(b *bytes.Buffer, d *json.Decoder, open json.Delim, depth int) bool {
	b.WriteString(open.String())
	seen := map[string]bool{}
	for i := 0; d.More(); i++ {
		if i > 0 {
			b.WriteString(",")
		}
		if open == '{' {
			from := d.InputOffset()
			t, err := d.Token()
			name, isName := t.(string)
			if err != nil || !isName || seen[name] || name == "<<" || d.InputOffset()-from > maxKey {
				return false
			}
			seen[name] = true
			if !jsonValue(b, d, name, depth) {
				return false
			}
			b.WriteString(":")
		}
		t, err := d.Token()
		if err != nil || !jsonValue(b, d, t, depth+1) {
			return false
		}
	}
	t, err := d.Token()
	end, isEnd := t.(json.Delim)
	b.WriteString(end.String())
	return err == nil && isEnd
}
