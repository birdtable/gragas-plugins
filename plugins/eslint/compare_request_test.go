package main

import (
	"fmt"
	"path"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// planned is what gragas hands to compare for a config: every step of the plan's rounds answered, a read with the
// built file and a run with the print of its probe.
func planned(t *testing.T, path, config, built, rules string) []wire.Result {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	of := []wire.Config{{Path: path, Data: &wire.Bytes{Data: []byte(config)}}}
	var have []wire.Result
	for round := range rounds {
		plan, err := p.Plan(wire.PlanRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0", Config: of, Have: have}, For: wire.ForConfig, Target: "source", Round: round})
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range plan.Steps {
			if s.Read != nil {
				have = append(have, wire.Result{Kind: wire.KindRead, Files: []wire.File{{Path: s.Read.Glob, Data: wire.Bytes{Data: []byte(built)}}}})
				continue
			}
			zero := 0
			have = append(have, wire.Result{Kind: wire.KindRun, Exit: &zero, Stdout: &wire.Bytes{Data: []byte(`{"rules":` + rules + `}`)}})
		}
		if plan.Final {
			break
		}
	}
	return have
}

// TestCompareReadsThePrintsOfTheBuiltFile: ESLint fills a rule's defaults in, so what the project's print holds beside
// the rule book's entry is judged against what it prints of the built file alone. A folder that the built file names
// and the project's config does not is read too. Risk: a project that changed nothing reads as unread.
func TestCompareReadsThePrintsOfTheBuiltFile(t *testing.T) {
	ofPackage := func(folder string) packageEntries {
		return packageEntries{Folder: folder, Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}}}}
	}
	packages := []packageEntries{ofPackage("apps/web")}
	built := builtOf(t, "", packages...)
	config := "import preset from \"" + builtTarget + "\";\n\nexport default [...preset];\n"
	const filled = `{"no-console":[2,{"allow":[]}]}`
	req := wire.CompareRequest{
		ToolVersion: "10.16.0",
		Packages:    packages,
		Built:       []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
		Own:         []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
		Results:     planned(t, builtPath, config, built, filled),
	}
	ofBuilt := planned(t, builtRead, built, built, filled)
	for name, c := range map[string]struct {
		built []wire.Result
		want  []string
	}{
		"both prints":          {ofBuilt, []string{"logs covered"}},
		"no print of built":    {nil, []string{"logs weaker"}},
		"too few of the built": {ofBuilt[:1], []string{"unread prints of the built file: 1 were handed over and"}},
	} {
		req.BuiltResults = c.built
		out, err := buildPlugin(t).Compare(req)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			got = append(got, l.Rule+" "+string(l.Verdict))
		}
		for _, m := range out.Missing {
			got = append(got, m.Rule+" missing")
		}
		for _, u := range out.Unread {
			got = append(got, "unread "+u.Why)
		}
		if !slices.EqualFunc(got, c.want, strings.HasPrefix) {
			t.Errorf("%s: compare = %q, want %q", name, got, c.want)
		}
	}
}

// TestCompareCallsNoRuleMissingForAnAstroPrintLeftOut: ten packages take more prints than a read holds, so the last
// one's .astro print is not asked for. That says nothing of what ESLint holds there: the folder is named, unread.
func TestCompareCallsNoRuleMissingForAnAstroPrintLeftOut(t *testing.T) {
	var packages []packageEntries
	for n := range 10 {
		folder := fmt.Sprintf("p%d", n)
		files := folder + "/**"
		if n == 9 {
			files += "/*.astro"
		}
		packages = append(packages, packageEntries{Folder: folder, Entries: []packageEntry{ofPackage("no-console", nil, []string{files}, []string{"logs"})}})
	}
	built := builtOf(t, "", packages...)
	config := "import preset from \"" + builtTarget + "\";\n\nexport default [...preset];\n"
	const rules = `{"no-console":[2]}`
	out, err := buildPlugin(t).Compare(wire.CompareRequest{
		ToolVersion:  "10.16.0",
		Packages:     packages,
		Built:        []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
		Own:          []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
		Results:      planned(t, builtPath, config, built, rules),
		BuiltResults: planned(t, builtRead, built, built, rules),
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(out.Missing) != 0 {
		t.Errorf("missing = %+v", out.Missing)
	}
	if !slices.ContainsFunc(out.Unread, func(u wire.Unread) bool { return strings.HasPrefix(u.Why, "p9: ") }) {
		t.Errorf("p9 is not named: %+v", out.Unread)
	}
}

// TestCompareSaysAWeakerRuleBesideAPackagesObject: the unread takes "covered" away and nothing else.
func TestCompareSaysAWeakerRuleBesideAPackagesObject(t *testing.T) {
	packages := []packageEntries{{Folder: "apps/web", Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}}}}}
	built := builtOf(t, "", packages...)
	config := "import preset from \"" + builtTarget + "\";\nimport quiet from \"quiet-pkg\";\n\nexport default [...preset, quiet];\n"
	for printed, want := range map[string][]string{`{"no-console":[2]}`: nil, `{"no-console":[1]}`: {"logs weaker"}} {
		out, err := buildPlugin(t).Compare(wire.CompareRequest{
			ToolVersion: "10.16.0",
			Packages:    packages,
			Built:       []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
			Own:         []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
			Results:     planned(t, builtPath, config, built, printed),

			BuiltResults: planned(t, builtRead, built, built, `{"no-console":[2]}`),
		})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, l := range out.Lines {
			got = append(got, l.Rule+" "+string(l.Verdict))
		}
		if !slices.Equal(got, want) || len(out.Unread) != 0 || len(out.Unseen) != 1 || !strings.Contains(out.Unseen[0].Why, "holds quiet from quiet-pkg") {
			t.Errorf("%s: lines %v, unread %v, unseen %v", printed, got, out.Unread, out.Unseen)
		}
	}
}

// TestCompareSaysFilesOfOneKindThatAreIgnored: ESLint prints undefined for the probe of an ignored file, and the other
// probe of the folder must not speak for it.
func TestCompareSaysFilesOfOneKindThatAreIgnored(t *testing.T) {
	packages := []packageEntries{{Folder: "", Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}}}}}
	built := builtOf(t, "", packages...)
	for _, object := range []string{`{ ignores: ["**/*.js"] }`, `{ ignores: ["**/*.ts"] }`, `globalIgnores(["**/*.js"])`, `{ ignores: ["src/**/*.js"] }`} {
		config := "export default [{ rules: { \"no-console\": \"error\" } }, " + object + "];\n"
		results := planned(t, builtPath, config, built, `{"no-console":[2]}`)
		i := slices.IndexFunc(results, func(r wire.Result) bool { return r.Kind == wire.KindRun })
		results[i].Stdout = &wire.Bytes{Data: []byte("undefined\n")}
		out, err := buildPlugin(t).Compare(wire.CompareRequest{
			ToolVersion: "10.16.0",
			Packages:    packages,
			Own:         []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
			Results:     results,
		})
		if err != nil {
			t.Fatal(err)
		}
		if len(out.Lines) != 0 || !slices.ContainsFunc(out.Unseen, func(u wire.Unread) bool { return strings.Contains(u.Why, "no config is printed for some files") }) {
			t.Errorf("%s: lines %v, unread %v, unseen %v", object, out.Lines, out.Unread, out.Unseen)
		}
	}
}

// TestARowOfAPackageBeginsWithItsFolderAndOfTheRootWithTheRoot: a row of a package says which one it is about, and the
// root, which has no folder, in the words gragas names it by.
func TestARowOfAPackageBeginsWithItsFolderAndOfTheRootWithTheRoot(t *testing.T) {
	for folder, prefix := range map[string]string{"": "the root: ", "apps/web": "apps/web: "} {
		packages := []packageEntries{{Folder: folder, Entries: []packageEntry{{PresetEntry: wire.PresetEntry{Key: "no-console", Target: "source", Severity: wire.SeverityError, Rules: []string{"logs"}}}}}}
		built := builtOf(t, "", packages...)
		config := "export default [{ rules: { \"no-console\": \"error\" } }, { files: [\"" + path.Join(folder, "**/*.{js,ts}") + "\"] }, { files: [\"" + path.Join(folder, "legacy/**") + "\"], rules: { \"no-console\": \"off\" } }];\n"
		ask := func(undefined func(i int) bool) wire.CompareResponse {
			results := planned(t, builtPath, config, built, `{"no-console":[2]}`)
			for i := range results {
				if results[i].Kind == wire.KindRun && undefined(i) {
					results[i].Stdout = &wire.Bytes{Data: []byte("undefined\n")}
				}
			}
			out, err := buildPlugin(t).Compare(wire.CompareRequest{
				ToolVersion: "10.16.0", Packages: packages, Results: results,
				Own: []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			return out
		}
		none := ask(func(int) bool { return true })
		if !slices.ContainsFunc(none.Unread, func(u wire.Unread) bool { return u.Why == prefix+"no config was printed" }) {
			t.Errorf("%q: unread %v", folder, none.Unread)
		}
		// the first prints are the package's own, and those after them are of the folder the config names
		first := len(planned(t, builtPath, config, built, `{}`)) - 2
		below := ask(func(i int) bool { return i >= first })
		if !slices.ContainsFunc(below.Unseen, func(u wire.Unread) bool { return strings.HasPrefix(u.Why, prefix+"the config names ") }) {
			t.Errorf("%q: unseen %v", folder, below.Unseen)
		}
	}
}
