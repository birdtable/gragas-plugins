package main

import (
	"errors"
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"github.com/pelletier/go-toml/v2"
)

// settings is what the plugin reads of the project's lychee config: the files the run names, in the order lychee
// merges them, and their keys merged in that order.
type settings struct {
	files []string
	keys  map[string]any
	// leftOut are the patterns of exclude_path: lychee passes over a named file one of them matches.
	leftOut []*regexp.Regexp
}

// The plugin reads a config by an allowlist of the keys of lychee 0.24.2. A key is carried in the entry (offline as
// its value, optionKeys as its options), or is one of neutralKeys, or is refused: refusedKeys say why, and a key in
// none of the lists, one a later lychee adds among them, is refused by name.

// neutralKeys are the keys that cannot make the check pass a link it would fail, and why each cannot.
var neutralKeys = map[string]string{
	"basic_auth":            "it signs a request in",
	"cache_exclude_status":  "it only keeps results out of the cache",
	"format":                "the run names its own format",
	"github_token":          "it signs a request in",
	"glob_ignore_case":      "the run names files, not patterns",
	"header":                "it is sent with a request",
	"hidden":                "the run names files, so none is skipped as hidden",
	"host_concurrency":      "it only paces requests",
	"host_request_interval": "it only paces requests",
	"host_stats":            "it only adds to the report",
	"hosts":                 "it paces requests and sets their headers, host by host",
	"max_concurrency":       "it only paces requests",
	"mode":                  "it only styles the output",
	"no_ignore":             "the run names files, so none is skipped as ignored",
	"no_progress":           "it only styles the output",
	"retry_wait_time":       "it only paces retries",
	"threads":               "it only paces the run",
	"user_agent":            "it names the client",
	"verbose":               "it only adds to the log",
}

// refusedKeys are the keys the plugin does not serve, and why.
var refusedKeys = map[string]string{
	"archive":      "it asks a web archive about links",
	"cookie_jar":   "it names a file lychee writes",
	"dump":         "it lists links and checks none",
	"dump_inputs":  "it lists inputs and checks none",
	"exclude_file": "it names files of exclusions the plugin does not read",
	"files_from":   "it adds inputs the run did not name",
	"generate":     "it prints a generated text and checks nothing",
	"output":       "it writes the report to a file, and the plugin reads it from the tool's output",
	"preprocess":   "it runs a command over each file, which is code",
	"suggest":      "it asks a web archive about links",
}

// joinedKeys are the lists lychee joins across the configs it is given; every other key the later config replaces.
var joinedKeys = []string{"exclude", "exclude_path", "fallback_extensions", "include", "remap", "scheme"}

// offline is whether the run stays off the network: it does unless the config says offline = false.
func (s settings) offline() bool { return s.keys[entryKey] != false }

// readConfig reads the request's config: none, one TOML file, or the built file and one TOML file of the project's own,
// whose keys lie over the built file's.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{keys: map[string]any{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) > 2 {
		return s, plugin.Refusedf("/config/2/path", "the plugin reads the built file and one config of the project's, and %s is a third", config[2].Path)
	}
	read := map[string]map[string]any{}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		data := fmt.Sprintf("/config/%d/data", i)
		p := path.Clean(c.Path)
		base := strings.ToLower(path.Base(p))
		if !strings.Contains(base, "lychee") || path.Ext(base) != ".toml" {
			return s, plugin.Refusedf(at, "%s is not a lychee config name, which holds lychee and ends in .toml", c.Path)
		}
		if c.Data == nil {
			return s, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB), and a lychee config is not that long", c.Path)
		}
		keys, patterns, err := keysIn(data, c.Data.Data)
		if err != nil {
			return s, err
		}
		s.leftOut = append(s.leftOut, patterns...)
		read[p] = keys
		s.files = append(s.files, p)
	}
	if len(s.files) == 2 {
		if s.files[1] == builtName {
			slices.Reverse(s.files)
		}
		if s.files[0] != builtName {
			return s, plugin.Refusedf("/config/1/path", "the plugin reads one config of the project's beside %s, and %s and %s are two", builtName, s.files[0], s.files[1])
		}
	}
	for _, f := range s.files {
		for k, v := range read[f] {
			list, isList := v.([]any)
			held, heldList := s.keys[k].([]any)
			if isList && heldList && slices.Contains(joinedKeys, k) {
				v = append(slices.Clone(held), list...)
			}
			s.keys[k] = v
		}
	}
	return s, nil
}

// keysIn is the keys of one config, each held to the allowlist, and the patterns of its exclude_path. A refusal is at
// the path at.
func keysIn(at string, b []byte) (map[string]any, []*regexp.Regexp, error) {
	keys := map[string]any{}
	if err := toml.Unmarshal(b, &keys); err != nil {
		return nil, nil, plugin.Refusedf(at, "the config does not parse as TOML, so lychee would not load it: %v", err)
	}
	for _, k := range slices.Sorted(maps.Keys(keys)) {
		if why, refused := refusedKeys[k]; refused {
			return nil, nil, plugin.Refusedf(at, "%s is set, and %s", k, why)
		}
		if _, neutral := neutralKeys[k]; !neutral && k != entryKey && !slices.Contains(optionKeys, k) {
			return nil, nil, plugin.Refusedf(at, "%s is no key the plugin knows, so it cannot tell what it does to the check", k)
		}
	}
	if v, set := keys[entryKey]; set {
		if _, ok := v.(bool); !ok {
			return nil, nil, plugin.Refusedf(at, "offline is not true or false")
		}
	}
	if keys["cache"] == true {
		return nil, nil, plugin.Refusedf(at, "cache = true is refused: lychee would take a link %s holds as answered and not check it", cacheName)
	}
	var patterns []*regexp.Regexp
	if v, set := keys["exclude_path"]; set {
		var err error
		if patterns, err = compiled(v); err != nil {
			return nil, nil, plugin.Refusedf(at, "exclude_path cannot be read, so the plugin cannot tell which files it leaves out: %v", err)
		}
	}
	return keys, patterns, nil
}

// compiled is a list of patterns, matched anywhere in a path as lychee matches them.
func compiled(v any) ([]*regexp.Regexp, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, errors.New("it is not a list")
	}
	var out []*regexp.Regexp
	for _, x := range list {
		text, ok := x.(string)
		if !ok {
			return nil, errors.New("it holds something that is not text")
		}
		re, err := regexp.Compile(text)
		if err != nil {
			return nil, err
		}
		out = append(out, re)
	}
	return out, nil
}
