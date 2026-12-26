package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refusedAt is the pointer of a refusal by a config's content: the data of the config entry, so gragas can say which
// file of the project held it.
const refusedAt = "/config/0/data/text"

// refuseReachingConfig refuses a config whose content reaches beyond its one file: an extends of a file path (a run
// places only the config, so the base it names is not there), a references list (each entry is another project), or a
// compiler plugin (a language-service plugin is code the run would load). An extends of a package name, and the one path
// build asks the project for, are let through. Comments and trailing commas are read past (plain); a config that is no
// JSON object even so is refused, since tsc may follow an extends in it without a word. A rooted extends, one that
// climbs out of a package and a key that stands twice are refused. A config read follows the bases beside the config instead: see closure.
func refuseReachingConfig(config []wire.Config) error {
	for i, f := range config {
		if f.Data == nil {
			continue
		}
		at := fmt.Sprintf("/config/%d/data/text", i)
		paths, err := extendedPaths(at, f.Path, f.Data.Raw(), false)
		if err != nil {
			return err
		}
		// the line build asks the project for is the plugin's own wiring, and is let through
		folder := path.Dir(f.Path)
		if folder == "." {
			folder = ""
		}
		paths = slices.DeleteFunc(paths, func(p string) bool { return p == targetFrom(folder) })
		if len(paths) > 0 {
			return plugin.Refusedf(at, "the config file %q reaches beyond its one file: it extends %q, and the plan places only the config", f.Path, paths[0])
		}
	}
	return nil
}

// extendedPaths are the file paths the config named name extends, the ones that start with a dot. It refuses a key
// that stands twice, an extends that is rooted or that climbs out of its package, the compiler plugins, whichever file
// holds them, and a text that is no JSON object even after plain. The references list is refused too, but in a config
// read: tsc --showConfig opens no referenced project.
func extendedPaths(at, name string, data []byte, read bool) ([]string, error) {
	top, twice, err := members(plain(data))
	switch {
	case err != nil:
		return nil, plugin.Refusedf(at, "the config file %q is not read: it is no JSON object, even with comments and trailing commas allowed", name)
	case twice != "":
		return nil, plugin.Refusedf(at, "the config file %q has the key %q twice", name, twice)
	}
	var one string
	var many, paths []string
	if json.Unmarshal(top["extends"], &one) == nil {
		many = []string{one}
	} else {
		_ = json.Unmarshal(top["extends"], &many)
	}
	for _, e := range many {
		// tsc turns \ into / before it looks.
		s := strings.ReplaceAll(e, `\`, "/")
		switch {
		case rootedPath(s):
			return nil, plugin.Refusedf(at, "the config file %q reaches beyond its folder: it extends the absolute path %q", name, e)
		case strings.Contains(s, ":"):
			return nil, plugin.Refusedf(at, "the config file %q is refused: it extends %q, a URL form, and no package name holds a ':'", name, e)
		case strings.HasPrefix(s, "."):
			paths = append(paths, e)
		case slices.Contains(strings.Split(s, "/"), ".."):
			return nil, plugin.Refusedf(at, "the config file %q reaches beyond its package: it extends %q, and .. in a package's name leads out of it", name, e)
		}
	}
	if !read && set(top["references"]) {
		return nil, plugin.Refusedf(at, "the config file %q reaches beyond its one file: it references other projects, and the plan places only the config", name)
	}
	var options map[string]json.RawMessage
	_ = json.Unmarshal(top["compilerOptions"], &options)
	if set(options["plugins"]) {
		return nil, plugin.Refusedf(at, "the config file %q names compiler plugins, which are code the run would load", name)
	}
	return paths, nil
}

func set(v json.RawMessage) bool { return len(v) > 0 && string(v) != "null" }

// rootedPath says whether tsc takes s, written with /, for a path from a root: a first slash, or a drive.
func rootedPath(s string) bool {
	if strings.HasPrefix(s, "/") {
		return true
	}
	return len(s) >= 2 && s[1] == ':' && ('a' <= s[0]|0x20 && s[0]|0x20 <= 'z') && (len(s) == 2 || s[2] == '/')
}

// members are the top members of the JSON object data holds, by their exact names, and a name that stands twice.
func members(data []byte) (map[string]json.RawMessage, string, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return nil, "", errors.New("no object")
	}
	top, twice := map[string]json.RawMessage{}, ""
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return nil, "", err
		}
		key, _ := t.(string)
		var value json.RawMessage
		if err := dec.Decode(&value); err != nil {
			return nil, "", err
		}
		if _, ok := top[key]; ok {
			twice = key
		}
		top[key] = value
	}
	if _, err := dec.Token(); err != nil {
		return nil, "", err
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return nil, "", errors.New("text after the object")
	}
	return top, twice, nil
}
