package main

import (
	"fmt"
	"path"
	"strings"
	"time"

	toml "github.com/pelletier/go-toml/v2"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configName is the one config osv-scanner reads, which the plan always places and names with --config: a config
// found beside a manifest is otherwise dropped with a logged error, and the run would go on without its ignores.
const configName = "osv-scanner.toml"

// file is osv-scanner.toml as osv-scanner 2.7 decodes it: any other key is an error to the tool, and so to the plugin.
// A date may be a date, a date-time or absent, so each is read as it is written.
type file struct {
	IgnoredVulns      []ignoredVuln     `toml:"IgnoredVulns"`
	PackageOverrides  []packageOverride `toml:"PackageOverrides"`
	GoVersionOverride string            `toml:"GoVersionOverride"`
	ScanGoModVersion  bool              `toml:"ScanGoModVersion"`
}

type ignoredVuln struct {
	ID             string `toml:"id"`
	EffectiveUntil any    `toml:"effectiveUntil"`
	IgnoreUntil    any    `toml:"ignoreUntil"`
	Reason         string `toml:"reason"`
}

type packageOverride struct {
	Name           string         `toml:"name"`
	Version        string         `toml:"version"`
	Ecosystem      string         `toml:"ecosystem"`
	Group          string         `toml:"group"`
	NameIsRegex    bool           `toml:"nameIsRegex"`
	Ignore         bool           `toml:"ignore"`
	Vulnerability  vulnSection    `toml:"vulnerability"`
	License        map[string]any `toml:"license"`
	EffectiveUntil any            `toml:"effectiveUntil"`
	Reason         string         `toml:"reason"`
}

type vulnSection struct {
	Ignore bool `toml:"ignore"`
}

// exemption is one thing the config stops osv-scanner from reporting, as the entry's value lists it.
type exemption struct {
	Kind        string `json:"kind"`
	ID          string `json:"id,omitempty"`
	Name        string `json:"name,omitempty"`
	NameIsRegex bool   `json:"nameIsRegex,omitempty"`
	Version     string `json:"version,omitempty"`
	Ecosystem   string `json:"ecosystem,omitempty"`
	Group       string `json:"group,omitempty"`
	Reason      string `json:"reason"`
	Until       string `json:"until,omitempty"`
}

// shown is what the entry's value says of the config: what it exempts, and the two settings that change which Go
// standard library advisories a go.mod matches.
type shown struct {
	Exemptions        []exemption `json:"exemptions"`
	GoVersionOverride string      `json:"goVersionOverride,omitempty"`
	ScanGoModVersion  bool        `json:"scanGoModVersion,omitempty"`
}

// readConfig finds the one config of the request and reads it. No config is none: nothing is exempt. A path the plan
// could not place, a name other than osv-scanner.toml, a second config, and a config osv-scanner would not load, or
// that exempts without saying why, are refused.
func readConfig(config []wire.Config) (shown, error) {
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return shown{}, err
	}
	at := -1
	for i, c := range config {
		switch {
		case path.Base(c.Path) != configName || path.Dir(c.Path) != ".":
			return shown{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "osv-scanner reads %s at the root, and %s is not it", configName, c.Path)
		case at >= 0:
			return shown{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", i), "osv-scanner reads one config, and %s is a second", c.Path)
		}
		at = i
	}
	if at < 0 {
		return shown{Exemptions: []exemption{}}, nil
	}
	c := config[at]
	if c.Data == nil {
		return shown{}, plugin.Refusedf(fmt.Sprintf("/config/%d/path", at), "%s came with no bytes (a file over 1 MiB): the plugin reads a config the engine gives it", c.Path)
	}
	return parse(c.Data.Text(), fmt.Sprintf("/config/%d/data", at))
}

// parse reads a config's text into what the value shows: each ignored advisory id, then each package override that
// ignores the package or its advisories.
func parse(text, at string) (shown, error) {
	var f file
	dec := toml.NewDecoder(strings.NewReader(text)).DisallowUnknownFields()
	if err := dec.Decode(&f); err != nil {
		return shown{}, plugin.Refusedf(at, "osv-scanner would not load the config: %s", firstLine(err.Error()))
	}
	out := []exemption{}
	seen := map[string]bool{}
	for i, v := range f.IgnoredVulns {
		switch {
		case v.ID == "":
			return shown{}, plugin.Refusedf(at, "ignore %d has no id: it would ignore nothing, and a config that says so is a mistake", i+1)
		case strings.TrimSpace(v.Reason) == "":
			return shown{}, plugin.Refusedf(at, "the ignore of %s has no reason: an exemption says why", v.ID)
		case seen[v.ID]:
			return shown{}, plugin.Refusedf(at, "%s is ignored twice, and osv-scanner uses the first alone", v.ID)
		}
		seen[v.ID] = true
		until, err := when(v.EffectiveUntil)
		if err == nil && until == "" {
			until, err = when(v.IgnoreUntil)
		}
		if err != nil {
			return shown{}, plugin.Refusedf(at, "the ignore of %s: %s", v.ID, err)
		}
		out = append(out, exemption{Kind: "ignoredVuln", ID: v.ID, Reason: v.Reason, Until: until})
	}
	for i, o := range f.PackageOverrides {
		if len(o.License) > 0 {
			return shown{}, plugin.Refusedf(at, "package override %d sets a licence, and the plugin does not read licences", i+1)
		}
		if !o.Ignore && !o.Vulnerability.Ignore {
			continue
		}
		if strings.TrimSpace(o.Reason) == "" {
			return shown{}, plugin.Refusedf(at, "package override %d ignores advisories with no reason: an exemption says why", i+1)
		}
		until, err := when(o.EffectiveUntil)
		if err != nil {
			return shown{}, plugin.Refusedf(at, "package override %d: %s", i+1, err)
		}
		out = append(out, exemption{Kind: "packageOverride", Name: o.Name, NameIsRegex: o.NameIsRegex, Version: o.Version,
			Ecosystem: o.Ecosystem, Group: o.Group, Reason: o.Reason, Until: until})
	}
	return shown{Exemptions: out, GoVersionOverride: f.GoVersionOverride, ScanGoModVersion: f.ScanGoModVersion}, nil
}

// when writes a TOML date or date-time as it was written, "" for none.
func when(v any) (string, error) {
	switch t := v.(type) {
	case nil:
		return "", nil
	case time.Time:
		return t.Format(time.RFC3339), nil
	case toml.LocalDate:
		return t.String(), nil
	case toml.LocalDateTime:
		return t.String(), nil
	}
	return "", fmt.Errorf("a date is a TOML date or date-time, not %T", v)
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}
