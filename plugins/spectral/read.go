package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"go.yaml.in/yaml/v3"
)

// Spectral reads a ruleset with its own parsers and drops their errors: a .json file with jsonc-parser, any other with
// @stoplight/yaml, which merges a << key over its mapping. A ruleset they could read otherwise than this file does is
// refused, so that a rule's entry says what the run does.

// key refuses the keys that mean something else to Spectral than to the plugin.
func key(k string) error {
	switch k {
	case "<<":
		// Whether quoted or not: @stoplight/yaml tests the key's text.
		return errors.New("it holds a << key, which Spectral reads as a merge key over the keys before it")
	case "__proto__":
		return errors.New("it holds a __proto__ key, which Spectral does not keep")
	}
	return nil
}

func twice(k string) error {
	return fmt.Errorf("it holds the key %q twice in one mapping", k)
}

// keys refuses those keys at any depth of a value the preset writes.
func keys(v any) error {
	switch v := v.(type) {
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(v)) {
			if err := key(k); err != nil {
				return err
			}
			if err := keys(v[k]); err != nil {
				return err
			}
		}
	case []any:
		for _, item := range v {
			if err := keys(item); err != nil {
				return err
			}
		}
	}
	return nil
}

// readJSON reads a .json ruleset, which holds JSON and nothing else.
func readJSON(data string) (map[string]any, error) {
	if !utf8.ValidString(data) || !json.Valid([]byte(data)) {
		return nil, errors.New("it is not JSON: Spectral reads past a comment or a stray comma, and may read another ruleset")
	}
	dec := json.NewDecoder(strings.NewReader(data))
	dec.UseNumber()
	v, err := jsonValue(dec)
	if err != nil {
		return nil, err
	}
	doc, ok := v.(map[string]any)
	if !ok {
		return nil, errors.New("not a ruleset: it is no mapping")
	}
	return doc, nil
}

var (
	// The forms Spectral's parser reads as a number (determineScalarType of @stoplight/yaml-ast-parser).
	spectralNumber = regexp.MustCompile(`^([-+]?[0-9]+|0o[0-7]+|0x[0-9a-fA-F]+|[-+]?(\.[0-9]+|[0-9]+(\.[0-9]*)?)([eE][-+]?[0-9]+)?|[-+]?\.(inf|Inf|INF)|\.(nan|NaN|NAN))$`)
	// The one spelling of a number that both parsers read alike.
	decimal = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][-+]?[0-9]+)?$`)
)

// The largest whole number JavaScript holds exactly.
const exact = 1 << 53

// number refuses a number that is no plain decimal, one past what JavaScript holds, and a whole one it would round.
func number(text string) error {
	f, err := strconv.ParseFloat(text, 64)
	whole := !strings.ContainsAny(text, ".eE")
	if whole && err == nil {
		var n int64
		n, err = strconv.ParseInt(text, 10, 64)
		if err == nil && (n > exact || n < -exact) {
			err = strconv.ErrRange
		}
	}
	if !decimal.MatchString(text) || err != nil || math.IsInf(f, 0) {
		return fmt.Errorf("%q may be one value here and another to Spectral: quote it, or write a plain decimal no larger than 2^53", text)
	}
	return nil
}

// jsonValue is the next value of text that is valid JSON. A whole number is an int, as a YAML ruleset gives it.
func jsonValue(dec *json.Decoder) (any, error) {
	t, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := t.(type) {
	case json.Number:
		if err := number(t.String()); err != nil {
			return nil, err
		}
		if n, err := t.Int64(); err == nil {
			return int(n), nil
		}
		return t.Float64()
	case json.Delim:
		list, mapping := []any{}, map[string]any{}
		for dec.More() {
			var name string
			if t == '{' {
				n, err := dec.Token()
				if err != nil {
					return nil, err
				}
				name, _ = n.(string)
				if err := key(name); err != nil {
					return nil, err
				}
				if _, ok := mapping[name]; ok {
					return nil, twice(name)
				}
			}
			v, err := jsonValue(dec)
			if err != nil {
				return nil, err
			}
			if t == '{' {
				mapping[name] = v
			} else {
				list = append(list, v)
			}
		}
		if _, err := dec.Token(); err != nil {
			return nil, err
		}
		if t == '{' {
			return mapping, nil
		}
		return list, nil
	}
	return t, nil
}

// readYAML reads a YAML ruleset of one document.
func readYAML(data string) (map[string]any, error) {
	if !utf8.ValidString(data) {
		return nil, errors.New("it is not UTF-8")
	}
	// Go's parser ends a line at these and Spectral's does not, so what follows one in a comment is read by one only.
	if i := strings.IndexAny(data, "\u0085\u2028\u2029"); i >= 0 {
		r, _ := utf8.DecodeRuneInString(data[i:])
		return nil, fmt.Errorf("it holds %U, which Spectral does not read as a line break", r)
	}
	dec := yaml.NewDecoder(bytes.NewReader([]byte(data)))
	var node yaml.Node
	if err := dec.Decode(&node); errors.Is(err, io.EOF) {
		return nil, errors.New("not a ruleset: it is empty")
	} else if err != nil {
		return nil, fmt.Errorf("not a ruleset: %v", err)
	}
	if err := dec.Decode(new(yaml.Node)); !errors.Is(err, io.EOF) {
		return nil, errors.New("it holds more than one YAML document")
	}
	if err := check(&node); err != nil {
		return nil, err
	}
	var doc map[string]any
	if err := node.Decode(&doc); err != nil {
		return nil, fmt.Errorf("not a ruleset: %v", err)
	}
	if doc == nil {
		return nil, errors.New("not a ruleset: it is empty")
	}
	return doc, nil
}

// check refuses a tag, which Spectral does not read, and a key that is no string, a merge key or a second of its name.
// An alias holds no content of its own: what it names is checked where it is written.
func check(n *yaml.Node) error {
	if n.Style&yaml.TaggedStyle != 0 {
		return fmt.Errorf("line %d holds a tag, which Spectral does not read", n.Line)
	}
	// A plain scalar that either parser takes for a number, or Go for a time.
	if n.Kind == yaml.ScalarNode && n.Style == 0 {
		if tag := n.ShortTag(); tag == "!!int" || tag == "!!float" || tag == "!!timestamp" || spectralNumber.MatchString(n.Value) {
			if err := number(n.Value); err != nil {
				return fmt.Errorf("line %d: %w", n.Line, err)
			}
			// Spectral's YAML parser makes a BigInt of 2^53 itself; its JSON reader holds it.
			if i, err := strconv.ParseInt(n.Value, 10, 64); err == nil && i >= exact {
				return fmt.Errorf("line %d: %q is a BigInt to Spectral: quote it", n.Line, n.Value)
			}
		}
	}
	if n.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind == yaml.ScalarNode {
				if err := key(k.Value); err != nil {
					return err
				}
			}
			if k.Kind != yaml.ScalarNode || k.ShortTag() != "!!str" {
				return fmt.Errorf("line %d holds a key that is no string: quote it", k.Line)
			}
			if seen[k.Value] {
				return twice(k.Value)
			}
			seen[k.Value] = true
		}
	}
	for _, c := range n.Content {
		if err := check(c); err != nil {
			return err
		}
	}
	return nil
}
