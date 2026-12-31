package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/contract"
)

// bundle is the version of the bundle this source builds, plugins/golangci-lint/<bundle>/: the newest folder. A
// released folder never changes (gate/ledger.sh), so a change to the plugin is the next version's folder, and the
// tests of the module read that one.
const bundle = "8.0.0"

// TestTheAdapterAndTheManifestAreTheBundlesVersion: the adapter the plugin embeds and the manifest beside the .wasm both
// say the version of the folder. Risk: a folder whose plugin calls itself another version.
func TestTheAdapterAndTheManifestAreTheBundlesVersion(t *testing.T) {
	for _, f := range []string{"adapter.yaml", filepath.Join(bundle, "plugin.json")} {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Version string `yaml:"version" json:"version"`
		}
		if err := yaml.Unmarshal(data, &m); err != nil {
			t.Fatal(err)
		}
		if m.Version != bundle {
			t.Errorf("%s says version %q, and the bundle is %s", f, m.Version, bundle)
		}
	}
}

// TestManifestIsTheSchemasShape holds plugin.json to the manifest schema's tool shape: every required key is there
// and no other key is (the schema is strict). The full check of the file is `gragas plugin test`'s.
func TestManifestIsTheSchemasShape(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Defs struct {
			Tool struct {
				Required   []string       `json:"required"`
				Properties map[string]any `json:"properties"`
			} `json:"tool"`
		} `json:"$defs"`
	}
	if err := json.Unmarshal(contract.Manifest(), &doc); err != nil {
		t.Fatal(err)
	}
	schema := doc.Defs.Tool
	for _, k := range schema.Required {
		if _, ok := m[k]; !ok {
			t.Errorf("plugin.json has no %s", k)
		}
	}
	for k := range m {
		// The pinned gragas knows code_configs, config and counted; the SDK's schema does not yet. These exceptions
		// stay until go.mod requires an SDK version whose schema has the keys, and go in the change that requires it.
		// The SDK's schema is of contract 3, so build is one of them too.
		if _, ok := schema.Properties[k]; !ok && k != "code_configs" && k != "config" && k != "counted" && k != "build" && k != "members_add" {
			t.Errorf("plugin.json has the key %s, which the manifest schema does not know", k)
		}
	}
	if m["tool"] != "golangci-lint" || !slices.Equal(toStrings(m["provides"]), []string{"plan", "entries", "findings", "rank", "build", "compare", "report", "comments"}) {
		t.Errorf("tool or provides: %v %v", m["tool"], m["provides"])
	}
}

func toStrings(v any) []string {
	var out []string
	for _, e := range v.([]any) {
		out = append(out, e.(string))
	}
	return out
}

// TestManifestKeepsGosAndTheLintersCache: the grant names the two variables golangci-lint and the go it starts keep
// their caches by, so gragas gives each a folder it keeps, behind the block too, and needs the feature that holds that.
// Not GOMODCACHE: the folder it would be given is empty, and Go would find no module in it. Risk: a run that cannot
// keep a cache, or one that looks for the project's modules where none are.
//
// What the kept cache could answer wrongly: its key holds a linter's settings and the Go files, not the config file, how
// its numbers are written or what a file a setting names holds. So a run loads each config as the plugin writes it
// (TestARunLoadsThePluginsWritingOfEveryConfig, TestTheKeptCacheGivesNoReadingsAnswerToAnother), and is given no
// header template's file (TestARunRefusesAHeaderTemplatesFile).
func TestManifestKeepsGosAndTheLintersCache(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Needs    []string `json:"needs"`
		Programs []struct {
			ID        string   `json:"id"`
			CacheVars []string `json:"cache_vars"`
		} `json:"programs"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.Programs) != 1 || !slices.Equal(m.Programs[0].CacheVars, []string{"GOCACHE", "GOLANGCI_LINT_CACHE"}) {
		t.Errorf("programs = %+v, want one with cache_vars GOCACHE and GOLANGCI_LINT_CACHE", m.Programs)
	}
	if !slices.Contains(m.Needs, "cache-vars") {
		t.Errorf("needs = %q, without cache-vars", m.Needs)
	}
}

// TestDepguardsRulesAreJoinedMemberByMember: depguard judges a file by every rule that matches it, so a member of
// its rules only adds refusals, and the manifest says so with the feature that holds it. Risk: two packages that
// each add a rule are a conflict.
func TestDepguardsRulesAreJoinedMemberByMember(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Needs      []string `json:"needs"`
		MembersAdd []struct {
			Key     string   `json:"key"`
			Options []string `json:"options"`
		} `json:"members_add"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if len(m.MembersAdd) != 1 || m.MembersAdd[0].Key != "depguard" || !slices.Equal(m.MembersAdd[0].Options, []string{"rules"}) {
		t.Errorf("members_add = %+v, want depguard's rules", m.MembersAdd)
	}
	if !slices.Contains(m.Needs, "members-add") {
		t.Errorf("needs = %v, without members-add", m.Needs)
	}
}

// TestManifestAsksForAModuleAndARootFile: gragas prints no run line of golangci-lint where no go.mod covers the
// project, and offers the built file at the project's root, where an editor reads it. Each needs its feature.
func TestManifestAsksForAModuleAndARootFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Needs    []string `json:"needs"`
		RootFile string   `json:"root_file"`
		Config   struct {
			Files []string `json:"files"`
		} `json:"config"`
		Build struct {
			Names []string `json:"names"`
		} `json:"build"`
		Wiring struct {
			GoModule bool `json:"go_module"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if !m.Wiring.GoModule || !slices.Contains(m.Needs, "go-module") {
		t.Errorf("wiring.go_module is %v and needs is %q, want true and go-module", m.Wiring.GoModule, m.Needs)
	}
	// gragas takes a root file that is one of the names the build writes and one the tool reads by itself.
	if m.RootFile != ".golangci.yml" || !slices.Contains(m.Needs, "root-file") || !slices.Contains(m.Build.Names, m.RootFile) || !slices.Contains(m.Config.Files, m.RootFile) {
		t.Errorf("root_file is %q and needs is %q, want .golangci.yml, built and read by the tool, and root-file", m.RootFile, m.Needs)
	}
}

// TestManifestRunsTheSecondFile: gragas prints the line that runs the rules at report, with {shown} once.
func TestManifestRunsTheSecondFile(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(bundle, "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m struct {
		Needs  []string `json:"needs"`
		Wiring struct {
			RunLineShown string `json:"run_line_shown"`
		} `json:"wiring"`
	}
	if err := json.Unmarshal(data, &m); err != nil {
		t.Fatal(err)
	}
	if line := m.Wiring.RunLineShown; line != "golangci-lint run --config {shown}" || !slices.Contains(m.Needs, "run-line-shown") {
		t.Errorf("wiring.run_line_shown is %q and needs is %q", line, m.Needs)
	}
}
