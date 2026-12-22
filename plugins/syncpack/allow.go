package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The config is read by an allowlist. Each key the plugin knows is carried in the entries or known not to weaken what
// `syncpack json` reports, and says which here. Any other key is refused by name, so a key that a later syncpack adds
// is refused and not passed over. No key known here makes `syncpack json` reach the network.
var (
	// harmless are the keys that leave the report as strict or stricter.
	harmless = []string{
		// An editor's schema address: syncpack reads and drops it.
		"$schema",
		// Extra places a dependency is read from: they add to the built-in ones and replace none.
		"customTypes",
		// Read by `syncpack format` only.
		"formatBugs", "formatRepository", "indent", "sortAz", "sortExports", "sortFirst", "sortPackages", "valueGroups",
		// Read by `syncpack update` only, the one command that asks a registry.
		"updateGroups", "minimumReleaseAge", "maxConcurrentRequests",
		// Where the project's package.json files are: its layout. source is also held inside the project below.
		"source", "sourceMode",
	}
	// selectors say which instances a semver group claims. A version group compares only what it claims, so it takes
	// those of them that claim by name or not at all: see versionGroups.
	selectors = []string{"dependencies", "dependencyTypes", "label", "packages", "specifierTypes"}
)

// settings is what the config says that the entries carry.
type settings struct {
	// strict ranks every suspect code at error.
	strict bool
	// raised are the codes a version group ranks at error.
	raised map[string]bool
}

// suspects are the codes syncpack ranks warn unless the config is strict, and raisable those of them a version group
// can rank itself. Every other code fails the run, so it is error. From syncpack's source, src/version_group/severity.rs
// (compute_severity) at 15.5.0; 15.3.3 has the same in src/version_group.rs.
var (
	suspects = []string{
		"DependsOnMissingCatalogDefinition", "DependsOnMissingSnapTarget", "InvalidLocalVersion", "RefuseToBanLocal",
		"RefuseToCatalogLocal", "RefuseToPinLocal", "RefuseToSnapLocal",
	}
	raisable = []string{"RefuseToPinLocal", "RefuseToSnapLocal"}
)

func (s settings) severity(code string) wire.Severity {
	if slices.Contains(suspects, code) && !s.strict && !s.raised[code] {
		return wire.SeverityWarning
	}
	return wire.SeverityError
}

// allowed reads a config's keys against the allowlist: what the entries carry, or why the config is refused.
func allowed(root map[string]json.RawMessage) (settings, string) {
	s := settings{raised: map[string]bool{}}
	for _, key := range sortedKeys(root) {
		raw := root[key]
		switch {
		case key == "strict":
			// Carried: the severity of the suspect codes.
			if json.Unmarshal(raw, &s.strict) != nil {
				return s, "has a strict that is not true or false"
			}
		case key == "versionGroups":
			if why := s.versionGroups(raw); why != "" {
				return s, why
			}
		case key == "semverGroups":
			if why := semverGroups(raw); why != "" {
				return s, why
			}
		case !slices.Contains(harmless, key):
			return s, "has the key " + unknown(key)
		}
	}
	return s, sources(root["source"])
}

func unknown(key string) string {
	return fmt.Sprintf("%q, which this plugin does not know to leave the checks as they are", key)
}

// sources holds source inside the project, with no pattern that takes a file back out of the run.
func sources(raw json.RawMessage) string {
	if raw == nil {
		return ""
	}
	var source []string
	if err := json.Unmarshal(raw, &source); err != nil {
		return "has a source that is not a list of patterns"
	}
	for _, p := range source {
		if outside(p) {
			return fmt.Sprintf("reaches beyond the project: source names %q", p)
		}
		if strings.HasPrefix(p, "!") {
			return fmt.Sprintf("leaves files out of the run: source names %q", p)
		}
	}
	return ""
}

func groups(name string, raw json.RawMessage) ([]map[string]json.RawMessage, string) {
	var list []map[string]json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil, "has a " + name + " that is not a list of groups"
	}
	return list, ""
}

// versionGroups holds each group to a rule as strict as the default one, which is one version of a dependency. An
// instance belongs to the first group that matches it, and a group compares its own instances only. So a group may
// claim by name, with dependencies, which takes every instance of a dependency together, and not by package, type or
// specifier, which would let two instances of one dependency differ.
func (s *settings) versionGroups(raw json.RawMessage) string {
	list, why := groups("versionGroups", raw)
	for i, g := range list {
		at := fmt.Sprintf("versionGroups[%d].", i)
		for _, key := range sortedKeys(g) {
			v := strings.TrimSpace(string(g[key]))
			switch {
			case key == "dependencies" || key == "label":
			case slices.Contains(selectors, key):
				return fmt.Sprintf("has %s%s, which splits the instances of a dependency between groups, and a group compares only its own", at, key)
			// Each holds the claimed instances to one version, or to none of the dependency at all.
			case key == "isBanned" || key == "pinVersion" || key == "preferVersion":
			// snapTo compares nothing where no snap target holds the dependency, and syncpack only warns of that.
			case key == "snapTo":
				return fmt.Sprintf("has %s%s, which compares nothing where no snap target holds the dependency", at, key)
			// catalog asks for one version and for it to be named in the catalog. sameRange, sameMinor and
			// semverRangeOnly let versions differ, and no entry carries that.
			case key == "policy" && v == `"catalog"`:
			// isIgnored leaves the claimed instances out of the report.
			case key == "isIgnored" && v == "false":
			case key == "severity":
				var codes map[string]string
				if json.Unmarshal(g[key], &codes) != nil {
					return "has a " + at + key + " that is not a mapping of codes to severities"
				}
				for _, code := range sortedKeys(codes) {
					// error is carried in the entry; fix is syncpack's own for a code it can repair; warn is lower.
					switch {
					// The entry ranks the code for the whole run, so a suspect is raised only by a group that claims every
					// instance: the first one, with no dependencies.
					case codes[code] == "error" && slices.Contains(suspects, code) && (i > 0 || g["dependencies"] != nil):
						return fmt.Sprintf("has %sseverity.%s set to error in a group that does not claim every instance, and the entry would say so of all of them", at, code)
					case codes[code] == "error":
						s.raised[code] = true
					case codes[code] == "fix" && !slices.Contains(raisable, code):
					default:
						return fmt.Sprintf("has %sseverity.%s set to %q, and the plugin takes error, or fix on a code syncpack can repair", at, code, codes[code])
					}
				}
			case key == "policy" || key == "isIgnored":
				return fmt.Sprintf("has %s%s set to %s, which holds fewer instances than the default does", at, key, v)
			default:
				return "has the key " + unknown(at+key)
			}
		}
	}
	return why
}

// semverGroups adds a range that versions must have. A group that ignores or is disabled takes instances out of the
// ranges a later group asks of them.
func semverGroups(raw json.RawMessage) string {
	list, why := groups("semverGroups", raw)
	for i, g := range list {
		at := fmt.Sprintf("semverGroups[%d].", i)
		for _, key := range sortedKeys(g) {
			v := strings.TrimSpace(string(g[key]))
			switch {
			case slices.Contains(selectors, key) || key == "range":
			case (key == "isIgnored" || key == "isDisabled") && v == "false":
			case key == "isIgnored" || key == "isDisabled":
				return fmt.Sprintf("has %s%s set to %s, which takes instances out of the range check", at, key, v)
			default:
				return "has the key " + unknown(at+key)
			}
		}
	}
	return why
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}
