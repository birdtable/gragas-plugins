package main

import (
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// held is compare's answer over the project's own files, each a path and a text, for packages whose entries are strict,
// noImplicitAny and noUnusedLocals, as gragas asks it: with no result of any run. Each line is said as
// "file:line rule verdict", and each unread file as its name.
func held(t *testing.T, folders []string, own ...[2]string) (lines, unread []string) {
	t.Helper()
	req := wire.CompareRequest{}
	for _, folder := range folders {
		pkg := wire.BuildPackage{Folder: folder}
		for _, e := range [][2]string{{"strict", "strict"}, {"noImplicitAny", "any"}, {"noUnusedLocals", "unused"}} {
			pkg.Entries = append(pkg.Entries, wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: e[0], Value: wire.Value("true"), Rules: []string{e[1]}}})
		}
		req.Packages = append(req.Packages, pkg)
	}
	for _, f := range own {
		req.Own = append(req.Own, wire.File{Path: f[0], Data: wire.Bytes{Data: []byte(f[1])}})
	}
	got, err := Tsc{}.Compare(req)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Missing) != 0 {
		t.Errorf("missing = %+v, want none: the config read holds what a file does not set", got.Missing)
	}
	for _, l := range got.Lines {
		lines = append(lines, fmt.Sprintf("%s:%d %s %s", l.File, l.Line, l.Rule, l.Verdict))
	}
	for _, u := range got.Unread {
		unread = append(unread, u.File)
	}
	return lines, unread
}

func want(t *testing.T, lines, unread, wantLines, wantUnread []string) {
	t.Helper()
	if !slices.Equal(lines, wantLines) || !slices.Equal(unread, wantUnread) {
		t.Errorf("lines %q, unread %q; want %q and %q", lines, unread, wantLines, wantUnread)
	}
}

// TestCompareHasNothingOfAConfigThatOnlyExtends: the line init asks for is all the file holds.
func TestCompareHasNothingOfAConfigThatOnlyExtends(t *testing.T) {
	lines, unread := held(t, []string{""}, [2]string{"tsconfig.json", `{"extends":"` + targetFrom("") + `"}`})
	want(t, lines, unread, nil, nil)
}

// TestCompareHoldsStrictSetOff: strict false is weaker at its line, and a member of strict set false is weaker where
// strict or that member is asked for, beside strict or without it.
func TestCompareHoldsStrictSetOff(t *testing.T) {
	lines, unread := held(t, []string{""}, [2]string{"tsconfig.json", "{\n \"compilerOptions\": {\n  \"strict\": false\n }\n}\n"})
	want(t, lines, unread, []string{"tsconfig.json:3 strict weaker"}, nil)
	lines, unread = held(t, []string{""}, [2]string{"tsconfig.json", "{\"compilerOptions\": {\n\"noImplicitAny\": false}}"})
	want(t, lines, unread, []string{"tsconfig.json:2 strict weaker", "tsconfig.json:2 any weaker"}, nil)
	lines, unread = held(t, []string{""}, [2]string{"tsconfig.json", "{\"compilerOptions\": {\"strict\": true,\n\"noImplicitAny\": false}}"})
	want(t, lines, unread, []string{"tsconfig.json:2 strict weaker", "tsconfig.json:2 any weaker"}, nil)
}

// TestCompareReadsCommentsAndTrailingCommas: as tsc does, and a comment of several lines moves no line number.
func TestCompareReadsCommentsAndTrailingCommas(t *testing.T) {
	lines, unread := held(t, []string{""}, [2]string{"tsconfig.json", "{\n /* a\n  comment */\n \"compilerOptions\": {\n  // why\n  \"noUnusedLocals\": true,\n  \"noImplicitReturns\": true,\n },\n}\n"})
	want(t, lines, unread, []string{"tsconfig.json:6 unused covered", "tsconfig.json:7  extra"}, nil)
}

// TestCompareSaysNothingOfAPackageWithNoFile: each file is its deepest package's, and no answer names a file it was
// not handed.
func TestCompareSaysNothingOfAPackageWithNoFile(t *testing.T) {
	lines, unread := held(t, []string{"", "apps/web", "lib"},
		[2]string{"apps/web/e2e/tsconfig.json", `{"compilerOptions":{"noUnusedLocals":false}}`})
	want(t, lines, unread, []string{"apps/web/e2e/tsconfig.json:1 unused weaker"}, nil)
}

// TestCompareNamesABrokenFile: a file that cannot be read is unread by its name, and the others are judged.
func TestCompareNamesABrokenFile(t *testing.T) {
	for _, broken := range []string{`{"compilerOptions":`, `[]`, `{"compilerOptions":3}`, `{"compilerOptions":{"strict":true,"strict":false}}`, ""} {
		lines, unread := held(t, []string{""}, [2]string{"tsconfig.a.json", broken}, [2]string{"tsconfig.json", `{"compilerOptions":{"noUnusedLocals":true}}`})
		want(t, lines, unread, []string{"tsconfig.json:1 unused covered"}, []string{"tsconfig.a.json"})
	}
}

// TestCompareHoldsEachConfigOfAFolder: the text of each is read, so a second config is judged as the first is.
func TestCompareHoldsEachConfigOfAFolder(t *testing.T) {
	loose := `{"compilerOptions":{"noUnusedLocals":false}}`
	lines, unread := held(t, []string{"a"}, [2]string{"a/tsconfig.json", `{}`}, [2]string{"a/tsconfig.build.json", loose})
	want(t, lines, unread, []string{"a/tsconfig.build.json:1 unused weaker"}, nil)
}

// TestCompareLeavesAMemberItsEntryLetsGo: a member of strict whose own entry is off, or asks for false, does not count
// against strict, wherever that entry stands. A member with no entry, or with one that asks for true, still does.
func TestCompareLeavesAMemberItsEntryLetsGo(t *testing.T) {
	entry := func(key, value string, off bool) wire.BuildEntry {
		e := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: key, Value: wire.Value(value), Rules: []string{key}}}
		e.Off = off
		return e
	}
	strict := entry("strict", "true", false)
	let := entry("strictNullChecks", "false", false)
	off := entry("strictNullChecks", "true", true)
	one := `{"compilerOptions":{"strictNullChecks":false}}`
	two := "{\"compilerOptions\":{\"strictNullChecks\":false,\n\"noImplicitAny\":false}}"
	for _, c := range []struct {
		name    string
		entries []wire.BuildEntry
		file    string
		want    []string
	}{
		{"asks for false", []wire.BuildEntry{strict, let}, one, []string{"1 strictNullChecks covered"}},
		{"off", []wire.BuildEntry{strict, off}, one, nil},
		{"after strict", []wire.BuildEntry{let, strict}, one, []string{"1 strictNullChecks covered"}},
		{"beside one with no entry", []wire.BuildEntry{strict, let}, two, []string{"2 strict weaker", "1 strictNullChecks covered"}},
		{"another entry asks for true", []wire.BuildEntry{strict, off, entry("strictNullChecks", "true", false)}, one,
			[]string{"1 strict weaker", "1 strictNullChecks weaker"}},
	} {
		got, err := Tsc{}.Compare(wire.CompareRequest{
			Packages: []wire.BuildPackage{{Entries: c.entries}},
			Own:      []wire.File{{Path: "tsconfig.json", Data: wire.Bytes{Data: []byte(c.file)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var lines []string
		for _, l := range got.Lines {
			lines = append(lines, fmt.Sprintf("%d %s %s", l.Line, l.Rule, l.Verdict))
		}
		if !slices.Equal(lines, c.want) || len(got.Unread) != 0 {
			t.Errorf("%s: lines %q, unread %v; want %q", c.name, lines, got.Unread, c.want)
		}
	}
}

// TestCompareHoldsTheStrictFamilyOfTypeScript6: strictBuiltinIteratorReturn is one of strict's, alwaysStrict is not.
func TestCompareHoldsTheStrictFamilyOfTypeScript6(t *testing.T) {
	lines, unread := held(t, []string{""}, [2]string{"tsconfig.json", "{\"compilerOptions\": {\"strict\": true,\n\"strictBuiltinIteratorReturn\": false}}"})
	want(t, lines, unread, []string{"tsconfig.json:2 strict weaker"}, nil)
	lines, unread = held(t, []string{""}, [2]string{"tsconfig.json", "{\"compilerOptions\": {\"strict\": true,\n\"alwaysStrict\": false}}"})
	want(t, lines, unread, []string{"tsconfig.json:1 strict covered"}, nil)
}

// TestCompareHasADirectionForEveryOptionTheRulesAsk: each asked option set the other way is weaker, never unread, and
// each set the checking way with no entry is an extra. Which way checks more is the compiler's option reference's.
func TestCompareHasADirectionForEveryOptionTheRulesAsk(t *testing.T) {
	for key, checks := range map[string]bool{
		"allowUnreachableCode": false, "allowUnusedLabels": false, "erasableSyntaxOnly": true,
		"forceConsistentCasingInFileNames": true, "isolatedModules": true,
		"noPropertyAccessFromIndexSignature": true, "verbatimModuleSyntax": true,
	} {
		for _, c := range []struct {
			asked, set bool
			want       wire.Verdict
		}{{true, !checks, wire.VerdictWeaker}, {true, checks, wire.VerdictCovered}, {false, checks, wire.VerdictExtra}} {
			var entries []wire.BuildEntry
			if c.asked {
				entries = []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: key, Value: wire.Value(strconv.FormatBool(checks)), Rules: []string{"r"}}}}
			}
			got, err := Tsc{}.Compare(wire.CompareRequest{
				Packages: []wire.BuildPackage{{Entries: entries}},
				Own:      []wire.File{{Path: "tsconfig.json", Data: wire.Bytes{Data: fmt.Appendf(nil, `{"compilerOptions":{%q:%t}}`, key, c.set)}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			if len(got.Lines) != 1 || got.Lines[0].Verdict != c.want || len(got.Unread) != 0 {
				t.Errorf("%s asked=%t set=%t: %+v, unread %v, want %s", key, c.asked, c.set, got.Lines, got.Unread, c.want)
			}
		}
	}
}
