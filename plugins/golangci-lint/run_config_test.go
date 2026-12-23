package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A run gives the config to the tool too, so it is held to the read's refusals and to those of what only a run does:
// gocritic's ruleguard opens the rule files the config names, and output.formats writes where the config says.
// manifest.json states config_loads_code false, which rests on these.
func TestARunRefusesAConfigBeforeAnyStep(t *testing.T) {
	custom := "linters:\n  settings:\n    custom:\n      x:\n        path: x.so\n"
	for _, c := range []struct{ name, config, want string }{
		{"a custom linter by path", custom, "custom linters"},
		{"a format's path", "output:\n  formats:\n    json:\n      path: out.json\n", "output.formats.json.path"},
		{"a format's path, folded", "Output.Formats.HTML.Path: out.html\n", "output.formats.html.path"},
		{"formats as a list", "output:\n  formats:\n    - json: {path: out.json}\n", "output.formats"},
		{"fixes applied", "issues:\n  fix: true\n", "issues.fix"},
		{"fixes applied, folded", "Issues.Fix: true\n", "issues.fix"},
		{"fix as a string", "issues:\n  fix: \"false\"\n", "issues.fix"},
		{"issues as a list", "issues:\n  - fix: true\n", "issues"},
		{"go.mod written", "run:\n  modules-download-mode: mod\n", "run.modules-download-mode"},
		{"go.mod written, folded", "Run.Modules-Download-Mode: mod\n", "run.modules-download-mode"},
		{"new code alone", "issues:\n  new: true\n", "issues.new "},
		{"new code alone, folded", "Issues.New: true\n", "issues.new "},
		{"new as a string", "issues:\n  new: \"false\"\n", "issues.new "},
		{"new from a merge base", "issues:\n  new-from-merge-base: main\n", "issues.new-from-merge-base"},
		{"new from a patch", "issues:\n  new-from-patch: p.diff\n", "issues.new-from-patch"},
		{"new from a revision", "Issues:\n  New-From-Rev: HEAD~1\n", "issues.new-from-rev"},
		{"tests off", "run:\n  tests: false\n", "run.tests"},
		{"tests off, folded", "Run.Tests: false\n", "run.tests"},
		{"slow linters dropped", "linters:\n  fast-only: true\n", "linters.fast-only"},
		{"paths moved", "output:\n  path-prefix: out\n", "output.path-prefix"},
		{"exclusions rebased", "run:\n  relative-path-mode: gomod\n", "run.relative-path-mode"},
		{"ruleguard rules", "linters:\n  settings:\n    gocritic:\n      settings:\n        ruleguard:\n          rules: rules.go\n", "ruleguard"},
		{"gocritic's settings as a list", "linters:\n  settings:\n    gocritic:\n      settings:\n        - ruleguard: {rules: rules.go}\n", "gocritic.settings"},
	} {
		for _, files := range [][]string{{"a/bad.go"}, {"a/notes.txt"}, nil} {
			p := newTest(t)
			req := runRequest(files, 0)
			req.Config = []wire.Config{cfg(".golangci.yml", c.config)}
			resp, err := p.Plan(req)
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("%s, files %v: got %d steps and %v, want a refusal that names %s", c.name, files, len(resp.Steps), err, c.want)
			}
		}
	}
}

// Every config of a run is judged, not the first alone, and one that was not given is not passed on.
func TestARunJudgesEveryConfig(t *testing.T) {
	p := newTest(t)
	req := runRequest([]string{"a/bad.go"}, 0)
	req.Config = append(req.Config, cfg(".golangci.yml", "output:\n  formats:\n    json:\n      path: out.json\n"))
	if _, err := p.Plan(req); err == nil {
		t.Error("a second config that names a format's path was planned")
	}
	req.Config = []wire.Config{{Path: ".golangci.yml"}}
	if _, err := p.Plan(req); err == nil {
		t.Error("a config with no bytes was planned")
	}
}

// A config that says a run writes nothing, or reads modules without writing go.mod, still runs.
func TestARunTakesAConfigThatWritesNothing(t *testing.T) {
	for _, config := range []string{
		"issues:\n  fix: false\n",
		"issues:\n  fix: null\n",
		"run:\n  modules-download-mode: readonly\n",
		"run:\n  modules-download-mode: vendor\n",
		"run:\n  modules-download-mode: \"\"\n",
		"issues:\n  new: false\n  new-from-rev: \"\"\n",
		"issues:\n  new: null\n  new-from-merge-base: null\n",
		"run:\n  tests: true\n  relative-path-mode: wd\n",
		"linters:\n  fast-only: false\noutput:\n  path-prefix: \"\"\n",
	} {
		req := runRequest([]string{"a/bad.go"}, 0)
		req.Config = []wire.Config{cfg(".golangci.yml", config)}
		if _, err := newTest(t).Plan(req); err != nil {
			t.Errorf("%q: %v", config, err)
		}
	}
}

// An ordinary config still runs,and ruleguard's rules are still read, since a read runs no linter.
func TestAPlainConfigRunsAndARuleguardConfigIsRead(t *testing.T) {
	p := newTest(t)
	req := runRequest([]string{"a/bad.go"}, 0)
	req.Config = []wire.Config{cfg(".golangci.yml", "version: \"2\"\nlinters:\n  enable: [gocritic]\n  settings:\n    gocritic:\n      settings:\n        hugeParam: {sizeThreshold: 80}\n")}
	resp, err := p.Plan(req)
	// The read of the named file, and the run.
	if err != nil || len(resp.Steps) != 2 || resp.Steps[1].Run == nil {
		t.Fatalf("a plain config: got %d steps and %v, want one run", len(resp.Steps), err)
	}
	if _, err := planConfig(p, cfg(".golangci.yml", "linters:\n  settings:\n    gocritic:\n      settings:\n        ruleguard:\n          rules: rules.go\n")); err != nil {
		t.Errorf("a read refused ruleguard rules: %v", err)
	}
}
