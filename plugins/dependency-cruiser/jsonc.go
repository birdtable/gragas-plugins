package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"strings"
)

func parseJSONC(text string) (map[string]any, error) {
	d := json.NewDecoder(strings.NewReader(plainJSON(text)))
	d.UseNumber()
	var out map[string]any
	if err := d.Decode(&out); err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the document")
	}
	if out == nil {
		return nil, errors.New("the document is null")
	}
	return out, nil
}

// plainJSON is text with its comments and its trailing commas taken out, strings left as they are.
func plainJSON(text string) string {
	var out bytes.Buffer
	comma := -1 // where a comma waits that nothing but space and comments has followed
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == '"':
			j := i + 1
			for j < len(text) && text[j] != '"' {
				if text[j] == '\\' {
					j++
				}
				j++
			}
			j = min(j+1, len(text))
			out.WriteString(text[i:j])
			i, comma = j-1, -1
			continue
		case strings.HasPrefix(text[i:], "//"):
			for i+1 < len(text) && text[i+1] != '\n' {
				i++
			}
			continue
		case strings.HasPrefix(text[i:], "/*"):
			end := strings.Index(text[i+2:], "*/")
			if end < 0 {
				return out.String() + "/*"
			}
			// The line breaks stay, so that a place in the plain text is on its line in the config.
			out.WriteByte(' ')
			out.WriteString(strings.Repeat("\n", strings.Count(text[i:i+end+4], "\n")))
			i += end + 3
			continue
		case c == ',':
			comma = out.Len()
		case c == '}' || c == ']':
			if comma >= 0 {
				out.Bytes()[comma] = ' '
			}
			comma = -1
		case c != ' ' && c != '\t' && c != '\r' && c != '\n':
			comma = -1
		}
		out.WriteByte(c)
	}
	return out.String()
}
