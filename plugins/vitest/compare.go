package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// found is the one value at the keys of v, nil where the config does not name it. Anything on the way that could put
// another value in its place is an error.
func found(v value, keys ...string) (*value, error) {
	for _, key := range keys {
		if !v.object() {
			return nil, fmt.Errorf("line %d: what holds %s is not an object literal", v.line, key)
		}
		if v.opaque != "" {
			return nil, errors.New(v.opaque)
		}
		next := v.members[key]
		if len(next) == 0 {
			return nil, nil
		}
		if len(next) > 1 {
			return nil, fmt.Errorf("line %d: %s stands twice", next[1].line, key)
		}
		v = next[0]
	}
	return &v, nil
}

// literal is the plain literal a value is: true, false or a string without an escape.
func literal(v value) (any, error) {
	if len(v.tokens) == 1 {
		switch t := v.tokens[0]; {
		case t.is("true"):
			return true, nil
		case t.is("false"):
			return false, nil
		case t.kind == str && !strings.Contains(t.text, `\`):
			return t.text, nil
		}
	}
	return nil, fmt.Errorf("line %d: the value is not a plain literal", v.line)
}

// counted are the files of own that Vitest reads: in a folder, vitest.config.* goes before vite.config.*. More than
// one of the kind that counts, and a workspace file, are unread.
func counted(own []wire.File) (files []wire.File, unread []wire.Unread) {
	folders := map[string]map[string][]wire.File{}
	for _, f := range own {
		dir, name := path.Split(f.Path)
		stem := strings.TrimSuffix(name, path.Ext(name))
		if stem == "vitest.workspace" {
			unread = append(unread, wire.Unread{File: f.Path, Why: "a workspace file sets settings of its own, which are not read"})
			continue
		}
		if folders[dir] == nil {
			folders[dir] = map[string][]wire.File{}
		}
		folders[dir][stem] = append(folders[dir][stem], f)
	}
	for _, dir := range slices.Sorted(maps.Keys(folders)) {
		same := folders[dir]["vitest.config"]
		if len(same) == 0 {
			same = folders[dir]["vite.config"]
		}
		if len(same) == 1 {
			files = append(files, same[0])
			continue
		}
		for _, f := range same {
			unread = append(unread, wire.Unread{File: f.Path, Why: "more than one config of this name in the folder, and which one Vitest takes is not read"})
		}
	}
	return files, unread
}

// Compare reads each config that counts as text, running nothing, and holds its settings to the entries.
func (Vitest) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	w, _, err := read(req.Packages)
	if err != nil {
		return wire.CompareResponse{}, err
	}
	if len(w) == 0 {
		return out, nil
	}
	// With no config of the project's there is nothing to compare, and every rule asked is missing.
	if len(req.Own) == 0 {
		rules := asked(w)
		for _, r := range slices.Sorted(maps.Keys(rules)) {
			out.Missing = append(out.Missing, wire.MissingRule{Rule: r, Folders: rules[r]})
		}
		return out, nil
	}
	files, unread := counted(req.Own)
	out.Unread = append(out.Unread, unread...)
	for _, f := range files {
		root, err := config(string(f.Data.Raw()))
		var test *value
		if err == nil {
			test, err = found(root, "test")
		}
		for _, name := range []string{"projects", "workspace"} {
			if err != nil || test == nil {
				break
			}
			var v *value
			if v, err = found(*test, name); err == nil && v != nil {
				err = fmt.Errorf("line %d: test.%s sets settings of its own, which are not read", v.line, name)
			}
		}
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		var why []string
		for _, key := range slices.Sorted(maps.Keys(w)) {
			theirs, line, err := at(root, test, key, req.ToolVersion)
			if err != nil {
				why = append(why, err.Error())
				continue
			}
			if theirs == w[key].value {
				continue
			}
			ours, _ := json.Marshal(w[key].value)
			got, _ := json.Marshal(theirs)
			looser := true
			for _, r := range slices.Sorted(maps.Keys(w[key].rules)) {
				out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: line, EndLine: line, Rule: r, Folders: w[key].rules[r],
					Verdict: wire.VerdictWeaker, Ours: ours, Theirs: got, Looser: &looser})
			}
		}
		if len(why) > 0 {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: strings.Join(why, "; ")})
		}
	}
	return out, nil
}

// at is what a config gives a setting of its test object, and the line that says so. A setting it does not name is
// Vitest's default, for the version the default is true of.
func at(root value, test *value, key, version string) (any, int, error) {
	line := root.line
	if test != nil {
		line = test.line
		v, err := found(*test, strings.Split(key, ".")...)
		if err != nil {
			return nil, 0, err
		}
		if v != nil {
			theirs, err := literal(*v)
			return theirs, v.line, err
		}
	}
	if !strings.HasPrefix(version, defaultsMajor) {
		return nil, 0, fmt.Errorf("line %d: test.%s is not set, and the default of Vitest %s is not known", line, key, version)
	}
	return defaults[key], line, nil
}
