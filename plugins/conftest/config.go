package main

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configFile is the one config Conftest reads, at the project root (its own name for it).
const configFile = "conftest.toml"

// signs are what a policy path must not hold. A read step's glob takes *, ?, brackets and braces as signs where
// Conftest takes them as letters, and Conftest splits a path at a colon into a data prefix and the path it loads.
const signs = "*?[]{}:"

// splitters are what a policy path or a namespace must not hold. Conftest 0.71.1 has viper split a plain string at a
// comma (stringToWeakSliceHookFunc in viper 1.21.0), and the --policy and --namespace flags the run passes are string
// slices (internal/commands/test.go), which pflag and viper read as one line of CSV: a quote is taken off, and nothing
// after a line break is read.
const splitters = ",\"\r\n"

// patterns are what makes Conftest 0.71.1 match a namespace as a pattern (runner/test.go), and the backslash that
// escapes in one.
const patterns = `*?[\`

// unset is a text or a list with nothing in it.
func unset(v any) bool {
	list, isList := v.([]any)
	return v == "" || isList && len(list) == 0
}

// settings is the part of conftest.toml the plugin reads: the keys are the flags' own names (Conftest's configuration
// docs). A policy folder defaults to "policy" and the namespace to "main", as the tool does.
type settings struct {
	policy        []string
	namespaces    []string
	allNamespaces bool
	combine       bool
}

// located is where the config's text came from, as a JSON pointer to its text in the request.
type located struct {
	text    string
	pointer string
}

// findConfig finds conftest.toml's text: in the config the engine found, or, when the engine gave the path with no
// data (a file over 1 MiB), in what a read of it gathered. ok is false when there is no such file; need is true when it
// is named but its bytes are not here yet, so the plan must read it.
func findConfig(config []wire.Config, have []wire.Result) (loc located, ok, need bool) {
	for i, c := range config {
		if c.Path != configFile {
			continue
		}
		if c.Data != nil {
			return located{c.Data.Text(), fmt.Sprintf("/config/%d/data/text", i)}, true, false
		}
		for j, r := range have {
			for k, f := range r.Files {
				if f.Path == configFile {
					return located{f.Data.Text(), fmt.Sprintf("/have/%d/files/%d/data/text", j, k)}, true, false
				}
			}
		}
		return located{}, false, true
	}
	return located{}, false, false
}

// readSettings reads conftest.toml. A file that does not parse, one that asks for what the plugin does not serve, and
// one that names a path outside the project are refused: the tool would fail, fetch a policy, or read a file the plan
// never places.
func readSettings(loc located, ok bool) (settings, error) {
	s := settings{policy: []string{"policy"}, namespaces: []string{"main"}}
	if !ok {
		return s, nil
	}
	var text map[string]any
	if err := toml.Unmarshal([]byte(loc.text), &text); err != nil {
		return s, plugin.Refusedf(loc.pointer, "%s is not TOML, so Conftest would not read it: %v", configFile, firstLine(err.Error()))
	}
	raw, err := folded(loc, text)
	if err != nil {
		return s, err
	}
	for _, key := range slices.Sorted(maps.Keys(raw)) {
		v := raw[key]
		switch key {
		case "policy", "namespace":
		// The keys below are the other flags of `conftest test` (0.71.1) that leave the findings as they are.
		// The run's own --output and --no-color win over these two.
		case "output", "no-color":
		// A run that prints nothing did not run, and no-fail changes the exit code only: the findings are the JSON.
		case "quiet", "no-fail":
		// The JSON output looks at none of these.
		case "suppress-exceptions", "junit-hide-message", "github-hide-passed":
		// trace writes to stderr. strict, rego-version and show-builtin-errors can stop the tool, which then prints no
		// results.
		case "trace", "strict", "rego-version", "show-builtin-errors":
		// tls is for fetching a policy, and stdin-filename names input the run does not give.
		case "tls", "stdin-filename":
		case "data", "update":
			if list, err := words(v); err != nil || len(list) > 0 {
				return s, plugin.Refusedf(loc.pointer, "%s sets %s: Conftest would fetch or read a file the plan does not place, so it is not served", configFile, key)
			}
		case "capabilities", "proto-file-dirs":
			if !unset(v) {
				return s, plugin.Refusedf(loc.pointer, "%s sets %s: Conftest would read a file the plan does not place, so it is not served: remove the key", configFile, key)
			}
		case "parser":
			if v != "" {
				return s, plugin.Refusedf(loc.pointer, "%s sets parser, which is not served: remove it, and give each file the extension Conftest reads it by", configFile)
			}
		case "ignore":
			if v != "" {
				return s, plugin.Refusedf(loc.pointer, "%s sets ignore, which is not served: remove it, and name only the files to test", configFile)
			}
		case "fail-on-warn":
			if v != false {
				return s, plugin.Refusedf(loc.pointer, "%s sets fail-on-warn, which is not served: remove it, since a warn rule is read as a warning", configFile)
			}
		case "all-namespaces":
			b, isBool := v.(bool)
			if !isBool {
				return s, plugin.Refusedf(loc.pointer, "%s: all-namespaces is %v, and it is true or false", configFile, v)
			}
			s.allNamespaces = b
		case "combine":
			b, isBool := v.(bool)
			if !isBool {
				return s, plugin.Refusedf(loc.pointer, "%s: combine is %v, and it is true or false", configFile, v)
			}
			s.combine = b
		default:
			return s, plugin.Refusedf(loc.pointer, "%s sets %q, a key the plugin does not serve: remove it", configFile, key)
		}
	}
	if v, set := raw["policy"]; set {
		list, err := words(v)
		if err != nil {
			return s, plugin.Refusedf(loc.pointer, "%s: policy is %v, and it is a path or a list of paths", configFile, v)
		}
		if len(list) > 0 {
			s.policy = list
		}
	}
	if v, set := raw["namespace"]; set {
		list, err := words(v)
		if err != nil {
			return s, plugin.Refusedf(loc.pointer, "%s: namespace is %v, and it is a name or a list of names", configFile, v)
		}
		if len(list) > 0 {
			s.namespaces = list
		}
	}
	for _, name := range slices.Concat(s.policy, s.namespaces) {
		if strings.ContainsAny(name, splitters) {
			return s, plugin.Refusedf(loc.pointer, "%s names the policy path or namespace %q, which holds a comma, a quote or a line break: Conftest splits a value there, and the plan reads it as written, so the two could check other rules", configFile, name)
		}
	}
	for _, n := range s.namespaces {
		if strings.ContainsAny(n, patterns) {
			return s, plugin.Refusedf(loc.pointer, "%s names the namespace %q, which Conftest reads as a pattern: name each namespace in full, or set all-namespaces", configFile, n)
		}
	}
	for _, p := range s.policy {
		if !plain(p) {
			return s, plugin.Refusedf(loc.pointer, "%s names the policy path %q, which is not a path below the project root: slash-separated, no step empty, . or .., not absolute", configFile, p)
		}
		if strings.ContainsAny(p, signs) {
			return s, plugin.Refusedf(loc.pointer, "%s names the policy path %q, which holds one of %s: the plan reads its files by a glob, and Conftest reads the path as written, so the two could read other folders", configFile, p, signs)
		}
	}
	return s, nil
}

// folded is the config's keys in lower case, as Conftest reads them: its config library folds every key, so Data and
// UPDATE are data and update to the tool. Two keys that fold to one name are refused, since the tool would keep one of
// them and the plugin cannot say which.
func folded(loc located, text map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(text))
	for _, key := range slices.Sorted(maps.Keys(text)) {
		low := strings.ToLower(key)
		if _, twice := out[low]; twice {
			return nil, plugin.Refusedf(loc.pointer, "%s sets %s twice, in two cases: Conftest reads keys in lower case and would keep only one", configFile, low)
		}
		out[low] = text[key]
	}
	return out, nil
}

// searchedExts are the extensions Conftest's config library tries, in its order, for a file named conftest at the root
// when no config file is named to it.
var searchedExts = []string{"json", "toml", "yaml", "yml", "properties", "props", "prop", "hcl", "tfvars", "dotenv", "env", "ini"}

// searched is whether Conftest would take the path for its config when no config file is named to it: conftest.<one of
// the extensions> at the root, in any case, since a file system may not tell cases apart. The case is folded as Unicode
// folds it, not lowered: a case-insensitive file system answers a lookup of conftest.json with confteſt.json (U+017F),
// which strings.ToLower leaves as it is.
func searched(p string) bool {
	name, ext, dotted := strings.Cut(p, ".")
	return dotted && strings.EqualFold(name, "conftest") &&
		slices.ContainsFunc(searchedExts, func(e string) bool { return strings.EqualFold(ext, e) })
}

// words reads a TOML string or a list of strings.
func words(v any) ([]string, error) {
	switch t := v.(type) {
	case string:
		return []string{t}, nil
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok {
				return nil, fmt.Errorf("%v is not text", e)
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, fmt.Errorf("%v is not text or a list", v)
}

// plain is a relative path of the project: slash-separated, no step empty, . or .., no backslash or NUL.
func plain(p string) bool {
	if p == "" || strings.HasPrefix(p, "/") || strings.ContainsAny(p, "\\\x00") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
