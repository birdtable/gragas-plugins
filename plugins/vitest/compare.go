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

// found is the value Vitest takes at the keys of v, nil where the config does not name it, and whether that is known:
// the last of a key wins, and so does a member written after whatever is not read. The error says what was not seen,
// and can come with a value that is known.
func found(v value, keys ...string) (*value, bool, error) {
	var unseen error
	for _, key := range keys {
		if !v.object() {
			return nil, false, fmt.Errorf("line %d: what holds %s is not an object literal", v.line, key)
		}
		if unseen == nil && v.opaque != "" {
			unseen = errors.New(v.opaque)
		}
		next := v.members[key]
		if len(next) == 0 {
			return nil, v.opaque == "", unseen
		}
		if unseen == nil && len(next) > 1 {
			unseen = fmt.Errorf("line %d: %s stands twice", next[1].line, key)
		}
		if v = next[len(next)-1]; v.shadowed {
			return &v, false, unseen
		}
	}
	return &v, true, unseen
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
// one of the kind that counts, and a workspace file, are unseen.
func counted(own []wire.File) (files []wire.File, unseen []wire.Unread) {
	folders := map[string]map[string][]wire.File{}
	for _, f := range own {
		dir, name := path.Split(f.Path)
		stem := strings.TrimSuffix(name, path.Ext(name))
		if stem == "vitest.workspace" || stem == "vitest.projects" {
			unseen = append(unseen, wire.Unread{File: f.Path, Why: "a workspace file sets settings of its own, which are not read"})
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
			unseen = append(unseen, wire.Unread{File: f.Path, Why: "more than one config of this name in the folder, and which one Vitest takes is not read"})
		}
	}
	return files, unseen
}

// Compare reads each config that counts as text, running nothing, and holds its settings to the entries.
func (Vitest) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}, Unseen: []wire.Unread{}}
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
	files, unseen := counted(req.Own)
	out.Unseen = append(out.Unseen, unseen...)
	for _, f := range files {
		root, err := config(string(f.Data.Raw()))
		if err != nil {
			said := wire.Unread{File: f.Path, Why: err.Error()}
			if errors.As(err, &refused{}) {
				out.Unread = append(out.Unread, said)
			} else {
				out.Unseen = append(out.Unseen, said)
			}
			continue
		}
		var why []string
		note := func(err error) {
			if err != nil && !slices.Contains(why, err.Error()) {
				why = append(why, err.Error())
			}
		}
		test, known, err := found(root, "test")
		note(err)
		if known && test != nil && !test.object() {
			note(fmt.Errorf("line %d: test is not an object literal", test.line))
			known = false
		}
		// Beside projects and a workspace only the settings no project can set are held.
		apart := false
		for _, name := range []string{"projects", "workspace"} {
			if !known || test == nil {
				break
			}
			v, _, err := found(*test, name)
			note(err)
			if v != nil {
				apart = true
				note(fmt.Errorf("line %d: test.%s sets settings of its own, which are not read", v.line, name))
			}
		}
		for _, key := range slices.Sorted(maps.Keys(w)) {
			if !known || apart && key == globalsKey {
				continue
			}
			theirs, line, err := at(root, test, key)
			note(err)
			if theirs == nil || theirs == w[key].value {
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
			out.Unseen = append(out.Unseen, wire.Unread{File: f.Path, Why: strings.Join(why, "; ")})
		}
	}
	return out, nil
}

// at is what a config gives a setting of its test object, and the line that says so: nil where that is not known. A
// setting it does not name is Vitest's default. The error says what was not seen.
func at(root value, test *value, key string) (any, int, error) {
	line := root.line
	if test != nil {
		line = test.line
		v, known, unseen := found(*test, strings.Split(key, ".")...)
		if !known {
			return nil, 0, unseen
		}
		if v != nil {
			theirs, err := literal(*v)
			if err != nil {
				return nil, 0, err
			}
			return theirs, v.line, unseen
		}
		return defaults[key], line, unseen
	}
	return defaults[key], line, nil
}
