package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"go.yaml.in/yaml/v3"
)

// rulesFile is the file build writes and ast-grep reads, rendered and never edited by hand.
const rulesFile = "rules.yml"

// merger is the plugin with its own build and compare over the SDK's, and its own plan and findings.
type merger struct{ plugin.Plugin }

// Compare says what the project's own rules do to the rulebook's.
func (m merger) Compare(r wire.CompareRequest) (wire.CompareResponse, error) { return compare(r), nil }

// readRule is a rule as a value to compare, its numbers as written, and its id.
func readRule(raw json.RawMessage) (any, string, error) {
	var rule map[string]any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&rule); err != nil {
		return nil, "", err
	}
	id, _ := rule["id"].(string)
	return rule, id, nil
}

// readDocuments reads a rules.yml: the comment lines that open it (the mark), kept as they are, and the
// rules, each document one mapping, as {"rules":[...]} in JSON with each mapping's keys in the file's order.
func readDocuments(text string) (head string, rules []byte, err error) {
	return walkDocuments(text, func(*yaml.Node) error { return nil })
}

// walkDocuments is readDocuments with a check of each rule's mapping, whose error ends the read.
func walkDocuments(text string, check func(*yaml.Node) error) (head string, rules []byte, err error) {
	lines := strings.SplitAfter(text, "\n")
	n := 0
	for n < len(lines) && strings.HasPrefix(lines[n], "#") {
		n++
	}
	head = strings.Join(lines[:n], "")
	dec := yaml.NewDecoder(strings.NewReader(strings.Join(lines[n:], "")))
	var b bytes.Buffer
	b.WriteString(`{"rules":[`)
	for i := 0; ; {
		var doc yaml.Node
		if err := dec.Decode(&doc); errors.Is(err, io.EOF) {
			break
		} else if err != nil {
			return "", nil, fmt.Errorf("document %d is not YAML: %w", i+1, err)
		}
		if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return "", nil, fmt.Errorf("document %d is not one rule, a mapping", i+1)
		}
		if err := check(&doc); err != nil {
			return "", nil, fmt.Errorf("document %d: %w", i+1, err)
		}
		if i > 0 {
			b.WriteString(",")
		}
		if err := nodeJSON(&b, doc.Content[0]); err != nil {
			return "", nil, fmt.Errorf("document %d: %w", i+1, err)
		}
		i++
	}
	b.WriteString("]}")
	return head, b.Bytes(), nil
}

// nodeJSON writes a YAML node as JSON, a mapping's keys in the file's order. An alias, a key that is not a string
// and a value JSON cannot hold are refused.
func nodeJSON(b *bytes.Buffer, n *yaml.Node) error {
	switch n.Kind {
	case yaml.MappingNode:
		b.WriteString("{")
		for i := 0; i < len(n.Content); i += 2 {
			k := n.Content[i]
			if k.Kind != yaml.ScalarNode || k.Tag != "!!str" {
				return fmt.Errorf("line %d: a key is not a string", k.Line)
			}
			if i > 0 {
				b.WriteString(",")
			}
			kb, _ := json.Marshal(k.Value)
			b.Write(kb)
			b.WriteString(":")
			if err := nodeJSON(b, n.Content[i+1]); err != nil {
				return err
			}
		}
		b.WriteString("}")
	case yaml.SequenceNode:
		b.WriteString("[")
		for i, c := range n.Content {
			if i > 0 {
				b.WriteString(",")
			}
			if err := nodeJSON(b, c); err != nil {
				return err
			}
		}
		b.WriteString("]")
	case yaml.ScalarNode:
		var v any
		if err := n.Decode(&v); err != nil {
			return fmt.Errorf("line %d: %w", n.Line, err)
		}
		vb, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("line %d: a value JSON cannot hold: %w", n.Line, err)
		}
		b.Write(vb)
	default:
		return fmt.Errorf("line %d: an alias or anchor, which a rule file does not use", n.Line)
	}
	return nil
}

// planRules is the rules of a rules.yml a plan takes, as readDocuments gives them, or why it takes none. A config read
// parses the file again in the SDK's plan, so a file of one JSON object to a line is read here without YAML
// (jsonDocuments), and any other file with nothing against it is parsed once, since the interpreter a plugin runs in pays for each parse by the rule. Any
// other is read again by namesCustomLanguages and readDocuments, which say what is wrong with it. So is one whose
// opening comment lines are not plain, and one that is not UTF-8 throughout.
func planRules(at, text string) ([]byte, error) {
	if utf8.ValidString(text) && plainOpening(text) {
		if _, rules, ok := jsonDocuments(text); ok && !jsonCustomLanguages(rules) {
			return rules, nil
		}
		if _, rules, err := walkDocuments(text, loadsNoCode); err == nil {
			return rules, nil
		}
	}
	custom, err := namesCustomLanguages(text)
	if custom {
		return nil, plugin.Refusedf(at, "%s holds customLanguages, which names code ast-grep would load", rulesFile)
	}
	_, rules, bad := readDocuments(text)
	if bad != nil {
		err = bad
	}
	if err != nil {
		return nil, plugin.Refusedf(at, "%s is not one rule to a YAML document: %v", rulesFile, err)
	}
	return rules, nil
}

// jsonCustomLanguages is holdsCustomLanguages of the rules jsonDocuments gives. It says true of what it cannot read, so
// that the YAML read says what is wrong.
func jsonCustomLanguages(rules []byte) bool {
	var doc struct {
		Rules []map[string]json.RawMessage `json:"rules"`
	}
	if json.Unmarshal(rules, &doc) != nil {
		return true
	}
	for _, r := range doc.Rules {
		for k := range r {
			if strings.EqualFold(k, "customLanguages") {
				return true
			}
		}
	}
	return false
}

// plainOpening is whether every comment line the text opens with is one line to YAML too, of characters it takes, and
// what follows them does not begin with a byte order mark.
func plainOpening(text string) bool {
	for _, line := range strings.SplitAfter(text, "\n") {
		if !strings.HasPrefix(line, "#") {
			return !strings.HasPrefix(line, "\ufeff")
		}
		if !sameCharacters(strings.TrimSuffix(line, "\n")) {
			return false
		}
	}
	return true
}

// Plan refuses a config this plugin does not write, before the SDK's plan reads it: the one config file is rules.yml, and
// it is one rule to a YAML document. Anything else is not what build writes, and ast-grep would
// read it as a rule or as nothing. It also refuses what names code ast-grep would load: customLanguages in the config,
// and a fixture that ast-grep would read as its project config.
func (m merger) Plan(r wire.PlanRequest) (wire.PlanResponse, error) {
	if r.For == wire.ForRun && len(r.Config) > 1 {
		return wire.PlanResponse{}, plugin.Refusedf("/config", "a run takes one %s, and was given %d config files", rulesFile, len(r.Config))
	}
	var rules []byte
	for i, c := range r.Config {
		at := fmt.Sprintf("/config/%d", i)
		if c.Path != rulesFile {
			return wire.PlanResponse{}, plugin.Refusedf(at+"/path", "the config file %q is not %s, the one file this plugin places and merges", c.Path, rulesFile)
		}
		if c.Data == nil && r.For == wire.ForRun {
			return wire.PlanResponse{}, plugin.Refusedf(at+"/path", "%s was sent without its bytes, as a config of more than 1 MiB is, so it cannot be checked", rulesFile)
		}
		var text string
		if c.Data != nil {
			text = string(c.Data.Data)
		}
		var err error
		if rules, err = planRules(at+"/data/text", text); err != nil {
			return wire.PlanResponse{}, err
		}
		if err := commentEndsItsLine(at+"/data/text", text); err != nil {
			return wire.PlanResponse{}, err
		}
	}
	for i, f := range r.Fixtures {
		if isProjectConfig(f) {
			return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/fixtures/%d", i), "ast-grep would read the file %s as its sgconfig, whose custom languages are code it loads", f)
		}
	}
	if r.For == wire.ForRun && len(r.Config) == 1 {
		read := readExtensions(rules)
		for i, f := range r.Fixtures {
			if !read[extension(f)] {
				return wire.PlanResponse{}, plugin.Refusedf(fmt.Sprintf("/fixtures/%d", i), "no rule reads this file's language: %s", f)
			}
		}
	}
	resp, err := m.Plugin.Plan(r)
	if err != nil {
		return resp, err
	}
	for _, s := range resp.Steps {
		if s.Run != nil {
			ownProject(s.Run)
		}
	}
	return resp, nil
}

// Findings holds the exit code to what was read (reads.go).
func (m merger) Findings(r wire.FindingsRequest) (wire.FindingsResponse, error) {
	resp, err := m.Plugin.Findings(r)
	if err != nil {
		return resp, err
	}
	return exitAgrees(r.Have, resp), nil
}

// projectFile is the project config the run places in the scratch folder and names, with the least ast-grep takes. Without
// one `scan` takes the first sgconfig.yml from the working folder upward, --rule or not, and its languageGlobs may give a
// fixture another language, or none. It is placed here and not by adapter.yaml, which has no word for it.
const projectFile = "sgconfig.yml"

// ownProject places projectFile and names it right after the subcommand. --config is a global flag that stands beside
// --rule.
func ownProject(run *wire.Run) {
	run.Argv = slices.Insert(run.Argv, 1, "--config", "{scratch}/"+projectFile)
	run.Place = append(run.Place, wire.File{Path: projectFile, Data: wire.Bytes{Data: []byte("ruleDirs: []\n")}})
}
