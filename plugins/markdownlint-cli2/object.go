package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"go.yaml.in/yaml/v3"
)

// object is a mapping that keeps the order of its keys, which markdownlint reads a config in: a later key that names
// a rule overrides an earlier one. Setting a key already held changes its value and leaves its place, as a
// JavaScript object does.
type object struct {
	keys []string
	vals map[string]any
}

func newObject() *object { return &object{vals: map[string]any{}} }

func (o *object) set(k string, v any) {
	if _, held := o.vals[k]; !held {
		o.keys = append(o.keys, k)
	}
	o.vals[k] = v
}

// maxDepth bounds a config's nesting: a config of markdownlint's is three deep.
const maxDepth = 32

// parseJSONC reads a JSON document with comments and trailing commas into objects, lists and scalars.
func parseJSONC(text string) (any, error) {
	d := json.NewDecoder(strings.NewReader(plainJSON(text)))
	d.UseNumber()
	v, err := jsonValue(d, 0)
	if err != nil {
		return nil, err
	}
	if _, err := d.Token(); !errors.Is(err, io.EOF) {
		return nil, errors.New("text after the document")
	}
	return v, nil
}

func jsonValue(d *json.Decoder, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("nested too deep")
	}
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := newObject()
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := jsonValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			o.set(k.(string), v)
		}
		_, err := d.Token()
		return o, err
	case json.Delim('['):
		list := []any{}
		for d.More() {
			v, err := jsonValue(d, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		_, err := d.Token()
		return list, err
	}
	return t, nil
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
			i += end + 3
			out.WriteByte(' ')
			// the lines a comment spans stay, so that a key keeps its line
			out.WriteString(strings.Repeat("\n", strings.Count(text[i-end-3:i+1], "\n")))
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

// parseYAML reads one YAML document into the same shapes. An alias is refused, since it can grow a small text
// without bound, and so is a key given twice, which the tool will not load.
func parseYAML(text string) (any, error) {
	var doc yaml.Node
	d := yaml.NewDecoder(strings.NewReader(text))
	if err := d.Decode(&doc); errors.Is(err, io.EOF) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var next yaml.Node
	if err := d.Decode(&next); !errors.Is(err, io.EOF) {
		return nil, errors.New("more than one document")
	}
	return yamlValue(&doc, 0)
}

func yamlValue(n *yaml.Node, depth int) (any, error) {
	if depth > maxDepth {
		return nil, errors.New("nested too deep")
	}
	switch n.Kind {
	case yaml.DocumentNode:
		return yamlValue(n.Content[0], depth)
	case yaml.MappingNode:
		o := newObject()
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i].Value
			if _, held := o.vals[k]; held {
				return nil, fmt.Errorf("line %d: a key is given twice", n.Content[i].Line)
			}
			v, err := yamlValue(n.Content[i+1], depth+1)
			if err != nil {
				return nil, err
			}
			o.set(k, v)
		}
		return o, nil
	case yaml.SequenceNode:
		list := []any{}
		for _, c := range n.Content {
			v, err := yamlValue(c, depth+1)
			if err != nil {
				return nil, err
			}
			list = append(list, v)
		}
		return list, nil
	case yaml.ScalarNode:
		var v any
		err := n.Decode(&v)
		return v, err
	}
	return nil, fmt.Errorf("line %d: an alias is not read", n.Line)
}

// plain is v with every object as a plain map, for marshalling.
func plain(v any) any {
	switch v := v.(type) {
	case *object:
		m := make(map[string]any, len(v.keys))
		for k, val := range v.vals {
			m[k] = plain(val)
		}
		return m
	case []any:
		list := make([]any, len(v))
		for i, val := range v {
			list[i] = plain(val)
		}
		return list
	}
	return v
}
