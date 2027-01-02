package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// in are the globs of the files below folder, "" for the config's, with each of the endings.
func in(folder string, endings []string) []string {
	var out []string
	for _, e := range endings {
		out = append(out, strings.TrimPrefix(folder+"/**/*"+e, "/"))
	}
	return out
}

// but are the globs of an outside exception: what is taken, and what is no difference.
func but(taken ...[]string) string {
	return written("outside", slices.Concat(append(taken, []string{"**/node_modules/**", ".gragas/**"})...))
}

// written is an exception by its field and its globs, in order.
func written(field string, globs []string) string {
	slices.Sort(globs)
	return field + " " + strings.Join(slices.Compact(globs), " ")
}

// TestEntriesSayWhatTheConfigLeavesOut holds except to include, files and exclude as tsc resolves them over extends.
func TestEntriesSayWhatTheConfigLeavesOut(t *testing.T) {
	ts, js := typeScriptEndings, javaScriptEndings
	for name, one := range map[string]struct {
		config, printed string
		bases           map[string]string
		beside          []string
		want            []string
	}{
		"nothing said":     {config: `{}`, printed: `{}`},
		"include all":      {config: `{"include":["**/*"]}`, printed: `{}`},
		"a folder":         {config: `{"include":["src"]}`, printed: `{"include":["src"]}`, want: []string{but(in("src", ts), in("", js))}},
		"with JavaScript":  {config: `{"include":["src"]}`, printed: `{"compilerOptions":{"allowJs":true},"include":["src"]}`, want: []string{but(in("src", ts), in("src", js))}},
		"a file's pattern": {config: `{"include":["src/*.ts","tool.?s"]}`, printed: `{"include":["src/*.ts","tool.?s"]}`, want: []string{"partial include"}},
		"one ending":       {config: `{"include":["src/**/*.ts"]}`, printed: `{"include":["src/**/*.ts"]}`, want: []string{but([]string{"src/**/*.ts"}, in("", js))}},
		"an exclude":       {config: `{"exclude":["test","**/*.spec.ts"]}`, printed: `{"exclude":["test","**/*.spec.ts"]}`, want: []string{written("files", append(in("test", ts), "**/*.spec.ts"))}},
		"output and packages": {
			config:  `{"compilerOptions":{"outDir":"dist"},"exclude":["node_modules","dist"]}`,
			printed: `{"compilerOptions":{"outDir":"./dist"},"exclude":["node_modules","dist"]}`,
		},
		"the default exclude": {
			config:  `{"compilerOptions":{"declarationDir":"types"}}`,
			printed: `{"compilerOptions":{"declarationDir":"./types"},"exclude":["/scratch/types"]}`,
		},
		"an include of a base": {
			config: `{"extends":"./configs/base.json"}`, printed: `{"include":["configs/../src"]}`,
			bases: map[string]string{"configs/base.json": `{"include":["../src"]}`},
			want:  []string{but(in("src", ts), in("", js))},
		},
		"files alone": {config: `{"files":["a.ts"]}`, printed: `{"files":["./a.ts"]}`, want: []string{"partial files"}},
		"files and include": {
			config: `{"files":["a.ts"],"include":["src"]}`, printed: `{"include":["src"]}`,
			want: []string{but(in("src", ts), in("", js), []string{"a.ts"})},
		},
		"a file that is excluded": {
			config: `{"files":["gen/a.ts"],"exclude":["gen"]}`, printed: `{"include":["src"],"exclude":["gen"]}`,
			want: []string{"outside", "partial exclude"},
		},
		"nothing below": {config: `{"include":["../other"]}`, printed: `{"include":["../other"]}`, want: []string{written("files", in("", ts))}},
		"a second tsconfig": {
			config: `{"include":["src"],"exclude":["src/old"]}`, printed: `{"include":["src"],"exclude":["src/old"]}`,
			beside: []string{"tsconfig.json", "tsconfig.test.json"},
			want: []string{
				"partial include, with tsconfig.test.json beside tsconfig.json, which is not read",
				"partial exclude, with tsconfig.test.json beside tsconfig.json, which is not read",
			},
		},
		"a base beside": {
			config: `{"extends":"./tsconfig.base.json","include":["src"]}`, printed: `{"include":["src"]}`,
			bases:  map[string]string{"tsconfig.base.json": `{}`},
			beside: []string{"tsconfig.base.json", "tsconfig.json"},
			want:   []string{but(in("src", ts), in("", js))},
		},
		"a second tsconfig and nothing left out": {config: `{}`, printed: `{}`, beside: []string{"tsconfig.json", "tsconfig.node.json"}},
	} {
		have := []wire.Result{}
		for path, text := range one.bases {
			have = append(have, given(0, 0, path, text))
		}
		if one.beside != nil {
			have = append(have, wire.Result{Kind: wire.KindRead, Paths: one.beside})
		}
		have = append(have, wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(one.printed)}})
		excepts, err := leftOut(wire.EntriesRequest{Scratch: "/scratch", Config: []wire.Config{cfg("tsconfig.json", one.config)}, Have: have})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		var got []string
		for _, e := range excepts {
			switch {
			case e.Partial:
				got = append(got, "partial "+e.At)
			case e.Outside != nil:
				got = append(got, written("outside", e.Outside))
			default:
				got = append(got, written("files", e.Files))
			}
			if !e.Partial && (e.On == nil || *e.On) {
				t.Errorf("%s: an exception that does not switch off: %s", name, must(json.Marshal(e)))
			}
		}
		// "outside" alone wants an outside exception of any globs.
		if len(one.want) > 0 && one.want[0] == "outside" && len(got) > 0 && strings.HasPrefix(got[0], "outside ") {
			got[0] = "outside"
		}
		if !slices.Equal(got, one.want) {
			t.Errorf("%s:\n got %q\nwant %q", name, got, one.want)
		}
	}
}

func must(b []byte, err error) string {
	if err != nil {
		return err.Error()
	}
	return string(b)
}

// TestABaseNamedLikeATsconfigIsReadWithItsContent: the names asked for beside the config take the base in too, and tsc
// still needs what it holds.
func TestABaseNamedLikeATsconfigIsReadWithItsContent(t *testing.T) {
	res, err := configRead(t, `{"extends":"./tsconfig.base.json"}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	var content, names bool
	for _, s := range res.Steps {
		content = content || s.Read != nil && s.Read.Glob == "tsconfig.base.json" && !s.Read.Names
		names = names || s.Read != nil && s.Read.Glob == "tsconfig*.json" && s.Read.Names
	}
	if !content || !names {
		t.Errorf("content %v, names %v", content, names)
	}
}

// TestExceptsLeaveOutWhatTheLockedTypeScriptDoes holds except to testdata/except/cases.json, which _npm holds to the
// locked TypeScript: of the files with an ending tsc takes, those excepted are those it does not check. A file of
// compiler output is left out by tsc and is no difference.
func TestExceptsLeaveOutWhatTheLockedTypeScriptDoes(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("testdata", "except", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var held struct {
		Files []string
		Cases []struct {
			Config, Printed json.RawMessage
			Bases           map[string]json.RawMessage
			Left            []string
			// Seven is what TypeScript 7.0.2 prints and leaves out, where that is not what 6.0.3 does.
			Seven *struct {
				Printed json.RawMessage
				Left    []string
			}
		}
	}
	if err := json.Unmarshal(data, &held); err != nil {
		t.Fatal(err)
	}
	if len(held.Cases) == 0 {
		t.Fatal("cases.json holds no case")
	}
	for i := range 2 * len(held.Cases) {
		one := held.Cases[i/2]
		version, printed, want := "6.0.3", one.Printed, one.Left
		if i%2 == 1 {
			version = "7.0.2"
			if one.Seven != nil {
				printed, want = one.Seven.Printed, one.Seven.Left
			}
		}
		have := []wire.Result{}
		for path, text := range one.Bases {
			have = append(have, given(0, 0, path, string(text)))
		}
		var hidden []string
		for _, f := range held.Files {
			if (strings.HasPrefix(f, ".") || strings.Contains(f, "/.")) && slices.Contains(typeScriptEndings, path.Ext(f)) {
				hidden = append(hidden, f)
			}
		}
		have = append(have, wire.Result{Kind: wire.KindRead, Paths: hidden}, wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: printed}})
		req := wire.EntriesRequest{Scratch: "/scratch", Config: []wire.Config{cfg("tsconfig.json", string(one.Config))}, Have: have}
		req.ToolVersion = version
		excepts, err := leftOut(req)
		if err != nil {
			t.Fatal(err)
		}
		matches := func(globs []string, file string) bool {
			return slices.ContainsFunc(globs, func(g string) bool { return anyHeld([]string{g}, []string{file}) })
		}
		var left []string
		for _, f := range held.Files {
			if slices.ContainsFunc(excepts, func(e wire.Except) bool {
				// A partial exception stands for every file tsc takes: no case of one here takes JavaScript.
				return e.Partial && path.Ext(f) != ".js" || e.Outside != nil && !matches(e.Outside, f) || matches(e.Files, f)
			}) {
				left = append(left, f)
			}
		}
		if !slices.Equal(left, want) {
			t.Errorf("%s at %s: except leaves out %q, tsc %q", one.Config, version, left, want)
		}
	}
}

// TestHiddenFilesAreAskedByNameAndSaid holds the reads of hidden names to a plan's steps, and what a read could not
// give, or a base from a package may add, to a partial exception.
func TestHiddenFilesAreAskedByNameAndSaid(t *testing.T) {
	res, err := configRead(t, `{}`, 0)
	if err != nil {
		t.Fatal(err)
	}
	var asked []string
	for _, s := range res.Steps {
		asked = append(asked, s.Read.Glob)
	}
	if len(asked) != 9 || !slices.Contains(asked, "**/.*.ts") || !slices.Contains(asked, "**/.*/**/*.ts") {
		t.Errorf("asked %q", asked)
	}
	// Eight bases and names beside them leave no room for the hidden ones.
	full := `{"extends":["./a","./b","./c","./d"]}`
	if res, err = configRead(t, full, 0); err != nil || len(res.Steps) != 9 {
		t.Fatalf("%d steps, %v; want the eight bases and the tsconfig names", len(res.Steps), err)
	}
	partial := func(config, printed string, have ...wire.Result) []string {
		have = append(have, wire.Result{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(printed)}})
		excepts, err := leftOut(wire.EntriesRequest{Config: []wire.Config{cfg("tsconfig.json", config)}, Have: have})
		if err != nil {
			t.Fatal(err)
		}
		var at []string
		for _, e := range excepts {
			if e.Partial {
				at = append(at, e.At)
			}
		}
		return at
	}
	if got := partial(full, `{}`); !slices.Equal(got, []string{"include"}) {
		t.Errorf("no room: %q", got)
	}
	left := wire.Result{Kind: wire.KindRead, Paths: []string{".a/b.ts"}, LeftOut: &wire.LeftOut{Paths: 2, Folders: 1}}
	if got := partial(`{}`, `{}`, left); !slices.Equal(got, []string{"include"}) {
		t.Errorf("names left out: %q", got)
	}
	pkg := `{"extends":"@tsconfig/node20","include":["src"]}`
	// An include leaves a base's files nothing to do but add.
	if got := partial(pkg, `{"include":["src"]}`); len(got) != 0 {
		t.Errorf("a base from a package beside an include: %q", got)
	}
	want := []string{"exclude, with the files of the base @tsconfig/node20, which are not read"}
	if got := partial(`{"extends":"@tsconfig/node20","exclude":["a"]}`, `{"exclude":["a"]}`); !slices.Equal(got, want) {
		t.Errorf("a base from a package and no include: %q", got)
	}
	if got := partial(`{"extends":"@tsconfig/node20"}`, `{}`); len(got) != 0 {
		t.Errorf("a base from a package and nothing left out: %q", got)
	}
	if got := partial(`{"extends":"@tsconfig/node20","files":["a.ts"]}`, `{}`); !slices.Equal(got, []string{"files"}) {
		t.Errorf("files set over the base's: %q", got)
	}
}

// TestExceptsStayWithinWhatGragasTakes holds the patterns gragas's globs cannot take, and the bounds past which it
// would refuse the whole answer, to a partial exception.
func TestExceptsStayWithinWhatGragasTakes(t *testing.T) {
	answer := func(name, config, printed string) []string {
		t.Helper()
		excepts, err := leftOut(wire.EntriesRequest{
			Config: []wire.Config{cfg(name, config)},
			Have:   []wire.Result{{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(printed)}}},
		})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, e := range excepts {
			if len(e.At) > mostBytes || !utf8.ValidString(e.At) {
				t.Errorf("%d bytes of at", len(e.At))
			}
			// The hidden files are not asked for here, which has its own test.
			if len(e.Files)+len(e.Outside) == 0 && !e.Partial {
				t.Errorf("an empty exception: %+v", e)
			}
			field := e.At
			switch {
			case e.Files != nil:
				field = "files " + strings.Join(e.Files, " ")
			case e.Outside != nil:
				field = "outside " + strings.Join(e.Outside, " ")
			}
			out = append(out, field)
		}
		return out
	}
	held := func(config, printed string, want ...string) {
		t.Helper()
		got := answer("tsconfig.json", config, printed)
		if !slices.Equal(got, want) {
			t.Errorf("%s: %q, want %q", config, got, want)
		}
	}
	held(`{"include":["src","!src/old"]}`, `{"include":["src","!src/old"]}`, "include")
	held(`{"exclude":["!src"]}`, `{"exclude":["!src"]}`, "exclude")
	held(`{"exclude":["../**/*.test.ts"]}`, `{"exclude":["../**/*.test.ts"]}`, "exclude")
	held(`{"exclude":["../other"]}`, `{"exclude":["../other"]}`, "exclude")
	held(`{"exclude":[".."]}`, `{"exclude":[".."]}`, "files **/*.cts **/*.mts **/*.ts **/*.tsx")
	held(`{"include":["../**/*"]}`, `{"include":["../**/*"]}`, "include")
	held(`{"include":["../other"]}`, `{"include":["../other"]}`, "files **/*.cts **/*.mts **/*.ts **/*.tsx")
	long := strings.Repeat("a", mostBytes)
	held(`{"exclude":["`+long+`"]}`, `{"exclude":["`+long+`"]}`, "exclude")
	var many []string
	for i := range 100 {
		many = append(many, fmt.Sprintf(`"%s%d"`, strings.Repeat("a", 500), i))
	}
	wide := `{"exclude":[` + strings.Join(many, ",") + `]}`
	held(wide, wide, "exclude")
	held(`{"files":["a*.ts"],"include":["src"]}`, `{"include":["src"]}`, "include and files")
	pkg := `{"extends":"` + strings.Repeat("é", mostBytes) + `","include":["src"]}`
	if got := answer("tsconfig.json", pkg, `{"include":["src"]}`); len(got) == 0 {
		t.Error("no exception")
	}
}

// TestSourcesBelowTheOutputFolderAreOutsideInclude holds that include leaves out the sources below an output folder, of
// which the compiler's own files alone are no difference.
func TestSourcesBelowTheOutputFolderAreOutsideInclude(t *testing.T) {
	printed := `{"compilerOptions":{"outDir":"./src"},"include":["test"]}`
	excepts, err := leftOut(wire.EntriesRequest{
		Config: []wire.Config{cfg("tsconfig.json", printed)},
		Have:   []wire.Result{{Kind: wire.KindRun, Stdout: &wire.Bytes{Data: []byte(printed)}}},
	})
	if err != nil || len(excepts) == 0 {
		t.Fatal(excepts, err)
	}
	if got := excepts[0].Outside; !slices.Contains(got, "src/**/*.d.ts") || slices.Contains(got, "src/**") {
		t.Errorf("outside %q", got)
	}
}
