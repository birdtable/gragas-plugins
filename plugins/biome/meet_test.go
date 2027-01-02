package main

import (
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

const other = "ts.size.2"

// notDone are the parts not carried out, each as "rule what folder".
func notDone(out wire.BuildResponse) string {
	var all []string
	for _, n := range out.NotDone {
		all = append(all, n.Rule+" "+n.What+" "+strings.Join(n.Folders, " "))
	}
	return strings.Join(all, "; ")
}

// A decision on one rule weakens no other rule of the same key where their files meet, and what it cannot do there is
// told.
func TestADecisionOnOneRuleLeavesAnotherAsItIs(t *testing.T) {
	const at20 = ` error {"maxAllowedComplexity":20}`
	decide := map[string]func(r *wire.BuildRequest, folder string){
		"leave-out": func(r *wire.BuildRequest, folder string) {
			r.LeftOut = []wire.RuleLeftOut{{Rule: other, Folders: []string{folder}}}
		},
		"level-warn": func(r *wire.BuildRequest, folder string) {
			r.Level = []wire.RuleLevel{{Rule: other, Level: "warn", Folders: []string{folder}}}
		},
		"change": func(r *wire.BuildRequest, folder string) {
			r.Changed = []wire.RuleChange{{Rule: other, Key: complexity, Value: wire.Value("40"), Folders: []string{folder}}}
		},
	}
	root := "**" + at20 + "; web/src/**" + at20
	for name, c := range map[string]struct {
		decision, folder, files string
		want, told              string
	}{
		"left out":       {"leave-out", "web", "web/src/**", root + "; web/**" + at20, other + " leave-out web"},
		"a level":        {"level-warn", "web", "web/src/**", root + `; web/src/** info {"maxAllowedComplexity":20}; web/**` + at20, other + " level-warn web"},
		"a number":       {"change", "web", "web/src/**", root + `; web/src/** error {"maxAllowedComplexity":40}; web/**` + at20, other + " change web"},
		"an untold glob": {"leave-out", "packages/sdk", "packages/s*/src/**", "**" + at20 + "; packages/s*/src/**" + at20 + "; packages/sdk/**" + at20, other + " leave-out packages/sdk"},
		"another folder": {"leave-out", "web", "lib/**", "**" + at20 + "; lib/**" + at20 + "; web/**" + at20, ""},
	} {
		a, b := entry("20"), entry("20")
		b.Files, b.Rules = []string{c.files}, []string{other}
		req := request(a, b)
		decide[c.decision](&req, c.folder)
		out, built := build(t, req)
		if got := written(built); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
		if got := notDone(out); got != c.told {
			t.Errorf("%s: not done %q, want %q", name, got, c.told)
		}
	}
	// Files that no file is in both of: what is left out of one is carried out.
	a, b := entry("20"), entry("20")
	a.Files, b.Files, b.Rules = []string{"src/**"}, []string{"lib/**"}, []string{other}
	req := request(a, b)
	req.LeftOut = []wire.RuleLeftOut{{Rule: other}}
	out, _ := build(t, req)
	want(t, notDone(out), "")
}

// Of two settings of one key that can meet, the stricter stands last.
func TestTheStricterStandsLast(t *testing.T) {
	loose, tight := entry("30"), entry("20")
	loose.Files, tight.Files = []string{"src/**"}, []string{"**/*.ts"}
	tight.Rules = []string{other}
	for _, req := range []wire.BuildRequest{request(loose, tight), request(tight, loose)} {
		_, c := build(t, req)
		want(t, written(c), `src/** error {"maxAllowedComplexity":30}; **/*.ts **/*.ts/* error {"maxAllowedComplexity":20}`)
	}
}

// A number changed for one rule of an entry is not taken for another that does not share it.
func TestANumberRaisedForOneRuleOfTwoIsTold(t *testing.T) {
	for value, c := range map[string]struct{ want, told string }{
		"40": {`** error {"maxAllowedComplexity":20}`, rule + " change "},
		"10": {`** error {"maxAllowedComplexity":10}`, ""},
	} {
		e := entry("20")
		e.Rules = []string{rule, other}
		req := request(e)
		req.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Value: wire.Value(value)}}
		out, built := build(t, req)
		want(t, written(built), c.want)
		want(t, fmt.Sprint(notDone(out)), c.told)
	}
}

// A last part after "**" that can name one of the folder's own names is not told, and one that cannot is.
func TestALastPartThatCanNameTheFolder(t *testing.T) {
	for glob, told := range map[string]bool{
		"**/*": true, "**/**": true, "**/*.ts": true, "**/*.{ts,js}": true, "**/gen": true,
		"**/sdk": false, "**/s*": false, "**/s{d,x}k": false, "**/{sdk": false, "**/[sdk": false, "**/sdk/*.ts": false,
	} {
		if _, got := within("packages/sdk", glob); got != told {
			t.Errorf("%s: told %v, want %v", glob, got, told)
		}
	}
}

// A rule left out takes no part in the number of its entry, a number that only tightens is carried out, and a part is
// named once.
func TestWhatIsCarriedOutIsNotTold(t *testing.T) {
	both := entry("20")
	both.Rules = []string{rule, other}
	gone := request(both)
	gone.LeftOut = []wire.RuleLeftOut{{Rule: other}}
	gone.Changed = []wire.RuleChange{{Rule: rule, Key: complexity, Value: wire.Value("40")}}
	out, c := build(t, gone)
	want(t, written(c), `** error {"maxAllowedComplexity":40}`)
	want(t, notDone(out), other+" leave-out ")

	strict, lowered := entry("10"), entry("20")
	lowered.Rules = []string{other}
	tightened := request(strict, lowered)
	tightened.Changed = []wire.RuleChange{{Rule: other, Key: complexity, Value: wire.Value("15")}}
	out, _ = build(t, tightened)
	want(t, notDone(out), "")

	twice := entry("20")
	twice.Files = []string{"packages/s*/src/**", "packages/s?k/**"}
	untold := request(twice)
	untold.Packages = append(untold.Packages, wire.BuildPackage{Folder: "packages/sdk", Tags: []string{}, Entries: []wire.BuildEntry{twice}})
	out, _ = build(t, untold)
	want(t, notDone(out), rule+" files packages/sdk")
}

// gragas reads a glob that matches a folder as reaching the files in it, and Biome matches a file's own path only: both
// are written.
func TestAGlobThatNamesAFolderReachesItsFiles(t *testing.T) {
	const at20 = ` error {"maxAllowedComplexity":20}`
	for glob, includes := range map[string]string{"src": "src src/*", "src/*": "src/* src/*/*", "**/gen": "**/gen **/gen/*", "src/**": "src/**"} {
		e := entry("20")
		e.Files = []string{glob}
		_, c := build(t, request(e))
		want(t, written(c), includes+at20)
	}
	e := entry("20")
	e.Files = []string{"**/gen"}
	req := request()
	req.Packages = append(req.Packages, wire.BuildPackage{Folder: "packages/sdk", Tags: []string{}, Entries: []wire.BuildEntry{e}})
	_, c := build(t, req)
	want(t, written(c), "packages/sdk/**/gen packages/sdk/**/gen/*"+at20)
}

// A leave-out that only lowers an entry to info, because another of its rules is at warn, is told.
func TestALeaveOutThatEndsAsInfoIsTold(t *testing.T) {
	e := entry("20")
	e.Rules = []string{rule, other}
	req := request(e)
	req.LeftOut = []wire.RuleLeftOut{{Rule: rule}}
	req.Level = []wire.RuleLevel{{Rule: other, Level: "warn"}}
	out, c := build(t, req)
	want(t, written(c), `** info {"maxAllowedComplexity":20}`)
	want(t, notDone(out), rule+" leave-out ")
}
