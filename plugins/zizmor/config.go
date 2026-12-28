package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	yaml "go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// audits is every audit of zizmor 1.32.0, sorted. A finding's ident is one of these.
var audits = strings.Fields(`adhoc-packages anonymous-definition archived-uses artipacked bot-conditions
cache-poisoning concurrency-limits dangerous-triggers dependabot-cooldown dependabot-execution
excessive-permissions forbidden-uses github-app github-env hardcoded-container-credentials impostor-commit
insecure-commands insecure-url-scheme known-vulnerable-actions misfeature obfuscation overprovisioned-secrets
ref-confusion ref-version-mismatch secrets-inherit secrets-outside-env self-hosted-runner self-repository
stale-action-refs superfluous-actions template-injection typosquat-uses undocumented-permissions unpinned-images
unpinned-tools unpinned-uses unredacted-secrets unsound-condition unsound-contains unsound-ternary
use-trusted-publishing`)

// silent are the audits of 1.32.0 that report nothing in this run: the first four need the network, which --offline
// shuts off, and every finding of the other five takes a stricter persona than the default, whose findings the run
// does not report (shown).
var silent = map[string]bool{
	"impostor-commit": true, "known-vulnerable-actions": true, "ref-confusion": true, "stale-action-refs": true,
	"anonymous-definition": true, "concurrency-limits": true, "secrets-outside-env": true, "self-hosted-runner": true,
	"undocumented-permissions": true,
}

// reports is whether an audit can report with its rule of the config. forbidden-uses does nothing until the config
// names what is allowed or what is denied.
func reports(id string, r rule) bool {
	if id == "forbidden-uses" {
		return r.Config["allow"] != nil || r.Config["deny"] != nil
	}
	return !silent[id]
}

// configNames are the files zizmor reads as its config.
var configNames = []string{"zizmor.yml", "zizmor.yaml", ".github/zizmor.yml", ".github/zizmor.yaml"}

var ignoreForm = regexp.MustCompile(`^[^:]+(:[1-9][0-9]*(:[1-9][0-9]*)?)?$`)

type file struct {
	Rules map[string]rule `yaml:"rules"`
}

type rule struct {
	Disable bool           `yaml:"disable"`
	Ignore  []string       `yaml:"ignore"`
	Config  map[string]any `yaml:"config"`
	Remap   struct {
		Severity string `yaml:"severity"`
	} `yaml:"remap"`
}

var severities = map[string]wire.Severity{
	"informational": wire.SeverityInfo,
	"low":           wire.SeverityWarning,
	"medium":        wire.SeverityError,
	"high":          wire.SeverityError,
}

// readConfig finds the one config of the request and reads it. No config is the empty one, with path "".
func readConfig(config []wire.Config) (string, file, error) {
	var f file
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return "", f, err
	}
	for i, c := range config {
		at := fmt.Sprintf("/config/%d/path", i)
		switch {
		case !slices.Contains(configNames, c.Path):
			return "", f, plugin.Refusedf(at, "zizmor does not read %s as its config", c.Path)
		case i > 0:
			return "", f, plugin.Refusedf(at, "zizmor reads one config, and %s is a second", c.Path)
		case c.Data == nil:
			return "", f, plugin.Refusedf(at, "%s came with no bytes (a file over 1 MiB)", c.Path)
		}
	}
	if len(config) == 0 {
		return "", f, nil
	}
	f, err := decode([]byte(config[0].Data.Text()))
	if err != nil {
		return "", f, plugin.Refusedf("/config/0/data", "zizmor would not load the config: %v", err)
	}
	return config[0].Path, f, nil
}

// decode reads the text of a config as zizmor would load it.
func decode(text []byte) (file, error) {
	var f file
	dec := yaml.NewDecoder(bytes.NewReader(text))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		// A type error says what is wrong on the lines under its first.
		if wrong, ok := errors.AsType[*yaml.TypeError](err); ok && len(wrong.Errors) > 0 {
			return f, errors.New(wrong.Errors[0])
		}
		line, _, _ := strings.Cut(err.Error(), "\n")
		return f, errors.New(line)
	}
	for id, r := range f.Rules {
		if _, ok := slices.BinarySearch(audits, id); !ok {
			return f, fmt.Errorf("zizmor 1.32.0 has no audit %q", id)
		}
		if _, ok := severities[r.Remap.Severity]; !ok && r.Remap.Severity != "" {
			return f, fmt.Errorf("%s: %q is not a severity", id, r.Remap.Severity)
		}
		for _, ig := range r.Ignore {
			if !ignoreForm.MatchString(ig) {
				return f, fmt.Errorf("%s: an ignore is file[:line[:column]], not %q", id, ig)
			}
		}
	}
	return f, nil
}
