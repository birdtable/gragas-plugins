package main

import (
	"bytes"
	"encoding/json/jsontext"
	"errors"
	"io"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// longestKey is under the length past which the YAML reader takes no key.
const longestKey = 1000

// readMerged is document for the JSON a merge answers, read as JSON: the YAML reader costs many times as much, and a
// long file of the project's is in it whole. Whatever the two might read differently, and whatever document refuses,
// goes to document.
func readMerged(data []byte) (*yaml.Node, error) {
	if asInYAML(data) {
		d := jsontext.NewDecoder(bytes.NewReader(data))
		if root, ok := jsonNode(d, data); ok && ended(d) && root.Kind == yaml.MappingNode && plain(root, 0) == nil {
			onRead(len(data))
			return root, nil
		}
	}
	return document(data)
}

// ended is whether d holds nothing after the value read.
func ended(d *jsontext.Decoder) bool {
	_, err := d.ReadToken()
	return errors.Is(err, io.EOF)
}

// asInYAML is whether the YAML reader takes data as a JSON reader does: UTF-8 whose every character it takes as it
// stands, and no escaped slash, which it does not know, nor half of a pair of surrogates, which it refuses. Past
// ASCII it refuses the controls below U+00A0 but U+0085, and U+FFFE and U+FFFF, and it reads U+0085, U+2028 and U+2029
// as line breaks. U+FEFF, a byte order mark, is left to it too.
func asInYAML(data []byte) bool {
	if bytes.Contains(data, []byte(`\/`)) || bytes.Contains(data, []byte(`\ud`)) || bytes.Contains(data, []byte(`\uD`)) ||
		!utf8.Valid(data) {
		return false
	}
	for _, r := range string(data) {
		switch {
		case r == '\n', r >= ' ' && r <= '~':
		case r < 0xa0, r == 0x2028, r == 0x2029, r == 0xfeff, r == 0xfffe, r == 0xffff:
			return false
		}
	}
	return true
}

// jsonNode is the next value of d, which reads data, as document would give it, false where it is not read or holds a
// key too long or written with a backslash: the YAML reader measures a key as written, not as read.
func jsonNode(d *jsontext.Decoder, data []byte) (*yaml.Node, bool) {
	t, err := d.ReadToken()
	if err != nil {
		return nil, false
	}
	n := &yaml.Node{Kind: yaml.ScalarNode, Line: 1}
	switch t.Kind() {
	case '{', '[':
		n.Kind, n.Tag, n.Style = yaml.MappingNode, "!!map", yaml.FlowStyle
		if t.Kind() == '[' {
			n.Kind, n.Tag = yaml.SequenceNode, "!!seq"
		}
		for k := d.PeekKind(); k != '}' && k != ']'; k = d.PeekKind() {
			key, from := n.Kind == yaml.MappingNode && len(n.Content)%2 == 0, d.InputOffset()
			c, ok := jsonNode(d, data)
			if !ok || key && (len(c.Value) > longestKey || bytes.IndexByte(data[from:d.InputOffset()], '\\') >= 0) {
				return nil, false
			}
			n.Content = append(n.Content, c)
		}
		_, err := d.ReadToken()
		return n, err == nil
	case '"':
		n.Tag, n.Value, n.Style = "!!str", t.String(), yaml.DoubleQuotedStyle
	default:
		// A number, a truth value or null: the tag is the one the YAML reader resolves its text to.
		n.Value = t.String()
		n.Tag = n.ShortTag()
	}
	return n, true
}
