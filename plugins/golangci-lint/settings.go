package main

import (
	"bytes"
	"fmt"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/declarative"
	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// settingsInput is the preset's one input, the manifest's preset.inputs: the file a rulebook keeps by hand, with what a
// binding has no place for. It is YAML, read as JSON, which the placed file is.
const settingsInput = "settings.yml"

// decided are the keys settings.yml may not hold: the bindings say which linters are on and how severe each one is,
// and the plugin writes the version and the keys a run needs to show every finding.
var decided = []string{
	"version", "severity",
	"linters.enable", "linters.disable", "linters.default", "linters.fast-only",
	"issues.max-issues-per-linter", "issues.max-same-issues", "issues.uniq-by-line",
	"run.relative-path-mode",
}

// settings is the rulebook's settings.yml, read: its text, its blocks under linters.settings, and where it stands in
// the request.
type settings struct {
	text   []byte
	blocks []string
	at     string
}

func (s settings) refusef(format string, args ...any) error {
	return plugin.Refusedf(s.at, settingsInput+": "+format, args...)
}

// readSettings is the request's settings.yml, held to everything that needs no binding.
func readSettings(inputs []wire.File) (settings, error) {
	i := slices.IndexFunc(inputs, func(f wire.File) bool { return f.Path == settingsInput })
	if i < 0 {
		return settings{}, plugin.Refusedf("/inputs", "the rulebook has no presets/golangci-lint/%s: write it, with {} for no settings", settingsInput)
	}
	s := settings{at: fmt.Sprintf("/inputs/%d/data", i)}
	text, err := yamlJSON(inputs[i].Data.Raw())
	if err != nil {
		return s, s.refusef("%v", err)
	}
	s.text = text
	// Looked for in the file as written too: YAML folds such a character away without a word.
	if bytes.ContainsAny(inputs[i].Data.Raw(), lineBreaks) || breaksLine(s.text) {
		return s, s.refusef("the file holds %s", lineBreakWhy)
	}
	root, err := document(s.text)
	if err != nil {
		return s, s.refusef("%v", err)
	}
	f, err := fold(root)
	if err != nil {
		return s, s.refusef("%v", err)
	}
	// The checks here ask for a key by its path, and the placed file is merged key by key: a dotted key in the root or
	// in linters or formatters would pass the first and stand beside the nested one in the second.
	for _, m := range []*yaml.Node{root, child(root, "linters"), child(root, "formatters"), child(child(root, "formatters"), "exclusions")} {
		if m == nil || m.Kind != yaml.MappingNode {
			continue
		}
		for i := 0; i < len(m.Content); i += 2 {
			if key := m.Content[i].Value; strings.Contains(key, ".") {
				return s, s.refusef("write %s as nested objects, not as one dotted key", key)
			}
		}
	}
	for _, key := range decided {
		if f.has(key) {
			return s, s.refusef("%s is decided by the bindings and the plugin, so take it out of the file", key)
		}
	}
	// What the plugin writes goes into these mappings, so each is one, under the name the plugin writes.
	for _, at := range [][]string{{"linters"}, {"linters", "settings"}, {"formatters"}, {"issues"}, {"run"}} {
		m := root
		if len(at) == 2 {
			m = child(root, at[0])
		}
		if m == nil {
			continue
		}
		key := at[len(at)-1]
		if n := child(m, key); n != nil && n.Kind != yaml.MappingNode {
			return s, s.refusef("%s is no object", key)
		}
	}
	for _, key := range []string{"linters", "issues", "run"} {
		if valueAt(root, []string{key}) != nil && child(root, key) == nil {
			return s, s.refusef("write %s as an object under that name, in lower case", key)
		}
	}
	s.blocks = f.under("linters.settings")
	return s, nil
}

// joined is the placed file: the preset of the bindings, then what settings.yml says. A settings block of a linter
// that does not run is left out, with a note: a retired rule or two bindings in conflict take a linter out of the
// entries, and the preset is still wanted then. A block that is no linter's is refused.
func (s settings) joined(preset string) (string, []string, error) {
	root, err := document([]byte(preset))
	if err != nil {
		return "", nil, err
	}
	on := standardLinters()
	if enable := valueAt(root, []string{"linters", "enable"}); enable != nil {
		for _, e := range enable.Content {
			// A formatter's name stands here until formattersOn moves it, and it is no linter that is on.
			if !slices.Contains(formatterNames, e.Value) {
				on = append(on, e.Value)
			}
		}
	}
	off := map[string]bool{}
	var notes []string
	for _, name := range s.blocks {
		switch {
		case slices.Contains(formatterNames, name):
			return "", nil, s.refusef("linters.settings.%s names a formatter, whose settings golangci-lint reads under formatters.settings.%s", name, name)
		case slices.Contains(on, name):
		case slices.Contains(enableable, name):
			off[name] = true
			notes = append(notes, fmt.Sprintf("%s: linters.settings.%s is left out of the file, since no binding has %s on", settingsInput, name, name))
		default:
			return "", nil, s.refusef("linters.settings.%s names no linter golangci-lint %s can enable", name, enableableAt)
		}
	}
	text := s.text
	if len(off) > 0 {
		theirs, err := document(s.text)
		if err != nil {
			return "", nil, s.refusef("%v", err)
		}
		leaveOut(theirs, nil, off)
		var b bytes.Buffer
		writeJSON(&b, theirs)
		text = b.Bytes()
	}
	merged, err := declarative.Merge([]byte(preset), text, nil)
	if err != nil {
		return "", nil, s.refusef("%v", err)
	}
	return string(merged), notes, nil
}

// runnable refuses a placed file that a run would not be given (runOnly), so the author hears it when the preset is
// written and not at the first run.
func (s settings) runnable(placed string) error {
	root, err := document([]byte(placed))
	if err != nil {
		return s.refusef("%v", err)
	}
	f, err := fold(root)
	if err != nil {
		return s.refusef("%v", err)
	}
	if why := runOnly(root, f); why != "" {
		return s.refusef("%s", why)
	}
	return nil
}

// leaveOut takes each key of a block of off out of the mapping m at the folded path at, however the key is written.
func leaveOut(m *yaml.Node, at []string, off map[string]bool) {
	var kept []*yaml.Node
	for i := 0; i+1 < len(m.Content); i += 2 {
		key, v := m.Content[i], m.Content[i+1]
		segs, err := keySegments(key.Value)
		if err == nil {
			path := append(slices.Clone(at), segs...)
			if len(path) >= 3 && path[0] == "linters" && path[1] == "settings" && off[path[2]] {
				continue
			}
			if v.Kind == yaml.MappingNode {
				leaveOut(v, path, off)
			}
		}
		kept = append(kept, key, v)
	}
	m.Content = kept
}
