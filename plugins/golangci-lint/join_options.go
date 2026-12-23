package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// An entry's options are its linter's linters.settings block. They join settings.yml's block key by key: two objects
// join, one value written the same twice is that value, and one key with two values, lists too, is refused by name.
// The file is then held as settings.yml alone is, so a key written twice under two spellings is refused with it.

// withOptions is s with every entry's options written into linters.settings.<linter>. With no options s is unchanged,
// its text byte for byte.
func (s settings) withOptions(entries []wire.PresetEntry) (settings, error) {
	if !slices.ContainsFunc(entries, hasOptions) {
		return s, nil
	}
	var doc, was map[string]any
	if err := decodeObject(s.text, &doc); err != nil {
		return s, s.refusef("%v", err)
	}
	if err := decodeObject(s.text, &was); err != nil {
		return s, s.refusef("%v", err)
	}
	linters := objectAt(doc, "linters")
	blocks := objectAt(linters, "settings")
	for i, e := range entries {
		if !hasOptions(e) {
			continue
		}
		at := fmt.Sprintf("/entries/%d/options", i)
		var opts map[string]any
		if err := decodeObject(e.Options, &opts); err != nil {
			return s, plugin.Refusedf(at, "the options of %s are not an object, which this plugin writes", e.Key)
		}
		have, _ := blocks[e.Key].(map[string]any)
		if have == nil {
			if _, written := blocks[e.Key]; written {
				return s, plugin.Refusedf(at, "linters.settings.%s is no object in %s", e.Key, settingsInput)
			}
			have = map[string]any{}
		}
		if key := joinInto(have, opts, "linters.settings."+e.Key); key != "" {
			return s, plugin.Refusedf(at, "%s has two values, between the options of %s and %s or another entry", key, e.Key, settingsInput)
		}
		blocks[e.Key] = have
		if !slices.Contains(s.blocks, e.Key) {
			s.blocks = append(slices.Clone(s.blocks), e.Key)
		}
	}
	// Options that say what settings.yml says already leave its text, and its order, as they are.
	if reflect.DeepEqual(was, doc) {
		return s, nil
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(doc); err != nil {
		return s, s.refusef("%v", err)
	}
	s.text = b.Bytes()
	return s, nil
}

func hasOptions(e wire.PresetEntry) bool {
	o := bytes.TrimSpace(e.Options)
	return len(o) > 0 && string(o) != "null" && string(o) != "{}"
}

// decodeObject reads data as one JSON object, each number as written.
func decodeObject(data []byte, into *map[string]any) error {
	d := json.NewDecoder(bytes.NewReader(data))
	d.UseNumber()
	if err := d.Decode(into); err != nil {
		return err
	}
	if *into == nil {
		*into = map[string]any{}
	}
	return nil
}

// objectAt is the object at key of m, made where the key is not there. readSettings has held each to be an object.
func objectAt(m map[string]any, key string) map[string]any {
	o, ok := m[key].(map[string]any)
	if !ok {
		o = map[string]any{}
		m[key] = o
	}
	return o
}

// joinInto joins from into to, and answers the first key, in order, that holds two values; "" for none.
func joinInto(to, from map[string]any, at string) string {
	for _, k := range slices.Sorted(maps.Keys(from)) {
		have, ok := to[k]
		if !ok {
			to[k] = from[k]
			continue
		}
		a, aObj := have.(map[string]any)
		b, bObj := from[k].(map[string]any)
		switch {
		case aObj && bObj:
			if key := joinInto(a, b, at+"."+k); key != "" {
				return key
			}
		case !reflect.DeepEqual(have, from[k]):
			return at + "." + k
		}
	}
	return ""
}
