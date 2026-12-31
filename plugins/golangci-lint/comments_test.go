package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// switched is one file of every form of comment tried on golangci-lint 2.15.0, obeyed and not. Each line that ends
// in a finding without a comment is marked with the linter after the sign "<".
var switched = []struct{ linter, src string }{
	{"errcheck", `package a

import "os"

func k() {
	os.Remove("a") //nolint
	os.Remove("a") // nolint:errcheck
	os.Remove("a") //nolint: errcheck, gosec
	os.Remove("a") //nolint:all
	os.Remove("a") //nolint:all because of it
	os.Remove("a") //nolint:ERRCHECK
	os.Remove("a") /* nolint:errcheck */
	os.Remove("a") //nolintlint
	os.Remove("a") //NOLINT
	os.Remove("a") // text nolint
	os.Remove("a") //nolint:gosec
	//nolint:errcheck // above a statement
	if true {
		os.Remove("a")
	}
	os.Remove("a")
}

//nolint:errcheck
func l() {
	os.Remove("a")

	os.Remove("a")
}

func m() { //nolint
	os.Remove("a")

	os.Remove("a")
}
`},
	{"errcheck", `//nolint:errcheck
package a

import "os"

func k() {
	os.Remove("a")
}
`},
	{"revive", `package a

func k() {
	var my_a = 1 //revive:disable-line
	var my_b = 1
	//revive:disable-next-line:var-naming
	var my_c = 1
	var my_d = 1
	_, _, _, _ = my_a, my_b, my_c, my_d
}

//revive:disable
func m() {
	var my_e = 1
	_ = my_e
}

//revive:enable
func n() {
	var my_f = 1
	_ = my_f
}
`},
	{"gosec", `package a

import "crypto/md5"

func k() {
	// #nosec G401 -- why
	_ = md5.New()
	_ = md5.New()
	// gosec:disable
	_ = md5.New()
	// #nosec
	if true {
		_ = md5.New()
		_ = md5.New()
	}
	//gosec:disable G401
	_ = md5.New()
	_ = md5.New()
	_ = md5.New() // #nosec
	//nosec
	_ = md5.New()
}
`},
	{"gosec", `package a

import "crypto/md5"

// #nosec

func l() {
	_ = md5.New()

	_ = md5.New()
}

func m() {
	_ = md5.New()
} // #nosec

func n() {
	_ = md5.New()
}
// #nosec

func o() {
	_ = md5.New()
}
`},
	{"gocyclo", `package a

//gocyclo:ignore
func k(x bool) {
	if x {
	}
}

// gocyclo:ignore
func l(x bool) {
	if x {
	}
}

//gocyclo:ignore why
func m(x bool) {
	if x {
	}
}
`},
	{"gocognit", `package a

//gocognit:ignore
func k(x, y bool) {
	if x {
		if y {
		}
	}
}

//gocognit:ignore why
func l(x, y bool) {
	if x {
		if y {
		}
	}
}
`},
	{"iface", `package a

//iface:ignore
type a interface{ A() }

//iface:ignore=unused,identical
type b interface{ B() }

//iface:ignore=unused
type c interface{ C() }

// iface:ignore
type d interface{ D() }
`},
	{"godoclint", `package a

//godoclint:disable
func A() {}

//godoclint:disable require-doc
func B() {}

func C() {}
`},
	{"godoclint", `//godoclint:disable

package a

func A() {}

func B() {}
`},
	{"exhaustive", `package a

type e int

const (
	x e = iota
	y
)

func k(v e) {
	//exhaustive:ignore
	switch v {
	case x:
	}

	switch v {
	case x:
	}

	// exhaustive:ignore
	switch v {
	case x:
	}
	//exhaustive:ignore

	switch v {
	case x:
	}
	//exhaustive:ignore
	_ = map[e]int{
		x: 1,
	}
}
`},
}

// silencedAbove are the lines, by the file's place in switched, that a comment below them silences: gosec and
// exhaustive hold a comment to the node go/ast ties it to, which may stand above it.
var silencedAbove = map[int][]int{4: {14, 18}, 10: {21}}

// TestCommentsCoverWhatTheToolSilences holds comments to the pinned golangci-lint: a line that has a finding with
// its comments taken out has none with them exactly when a listed comment of that linter, or of every linter, covers
// the line. A line of silencedAbove is silenced by a listed comment below it.
func TestCommentsCoverWhatTheToolSilences(t *testing.T) {
	tool := pinnedTool(t)
	p, err := newPlugin(adapter)
	if err != nil {
		t.Fatal(err)
	}
	for i, one := range switched {
		lines := func(src string) []int {
			dir := t.TempDir()
			for name, text := range map[string]string{
				"go.mod":        "module a\n\ngo 1.24\n",
				"a.go":          src,
				".golangci.yml": "version: \"2\"\nlinters:\n  default: none\n  enable: [" + one.linter + "]\n  settings:\n    revive:\n      rules:\n        - name: var-naming\n    gocyclo:\n      min-complexity: 1\n    gocognit:\n      min-complexity: 1\n    iface:\n      enable: [unused]\n    godoclint:\n      default: none\n      enable: [require-doc]\n    exhaustive:\n      check: [switch, map]\nissues:\n  max-issues-per-linter: 0\n  max-same-issues: 0\n  uniq-by-line: false\n",
			} {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			if out, err := exec.CommandContext(t.Context(), "git", "init", "-q", dir).CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			tool.Dir(dir).Env("PWD="+dir).Run("run", "--output.json.path", "report.json", "./...")
			b, err := os.ReadFile(filepath.Join(dir, "report.json"))
			if err != nil {
				t.Fatal(err)
			}
			var doc struct {
				Issues []struct {
					FromLinter string
					Pos        struct{ Line int }
				}
			}
			if err := json.Unmarshal(b, &doc); err != nil {
				t.Fatalf("%v: %s", err, b)
			}
			var out []int
			for _, is := range doc.Issues {
				if is.FromLinter != one.linter {
					t.Fatalf("file %d: %s", i, b)
				}
				// The import of crypto/md5 is a finding of its own, on a line no case is about.
				if is.Pos.Line != 3 || one.linter != "gosec" {
					out = append(out, is.Pos.Line)
				}
			}
			return out
		}
		// The same lines with no comment the tool knows: every slash pair becomes a plain word.
		bare := strings.Split(one.src, "\n")
		for j, l := range bare {
			if at := min(index(l, "//"), index(l, "/*")); at < len(l) {
				bare[j] = strings.TrimRight(l[:at], " \t")
			}
		}
		all, left := lines(strings.Join(bare, "\n")), lines(one.src)
		got, err := p.Comments(wire.CommentsRequest{ToolVersion: "2.15.0", Files: []wire.File{{Path: "a.go", Data: wire.Bytes{Data: []byte(one.src)}}}})
		if err != nil {
			t.Fatal(err)
		}
		if len(all) == 0 {
			t.Fatalf("file %d: no finding without its comments", i)
		}
		for _, line := range all {
			if slices.Contains(silencedAbove[i], line) {
				below := slices.ContainsFunc(got.Comments, func(c wire.Comment) bool {
					return line < c.Line && slices.Contains(c.Keys, one.linter)
				})
				if slices.Contains(left, line) || !below {
					t.Errorf("file %d line %d: silenced from below %v, such a comment listed %v", i, line, !slices.Contains(left, line), below)
				}
				continue
			}
			listed := slices.ContainsFunc(got.Comments, func(c wire.Comment) bool {
				return c.Line <= line && line <= c.EndLine && (len(c.Keys) == 0 || slices.Contains(c.Keys, one.linter))
			})
			if silenced := !slices.Contains(left, line); silenced != listed {
				t.Errorf("file %d line %d: the tool silences it %v, a listed comment covers it %v", i, line, silenced, listed)
			}
		}
	}
}

// index is where sep starts in s, and the length of s where it does not.
func index(s, sep string) int {
	if i := strings.Index(s, sep); i >= 0 {
		return i
	}
	return len(s)
}

// TestCommentsKeepTheirTextInTheContractsBound holds a long comment to the bound: past it, the answer for every file of
// the request is refused.
func TestCommentsKeepTheirTextInTheContractsBound(t *testing.T) {
	src := "package a\n\n//nolint " + strings.Repeat("é", textBound) + "\n"
	got, err := (&plug{}).Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.go", Data: wire.Bytes{Data: []byte(src)}}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Comments) != 1 {
		t.Fatalf("%d comments", len(got.Comments))
	}
	if text := got.Comments[0].Text; len(text) > textBound || len(text) < textBound-1 || !utf8.ValidString(text) {
		t.Errorf("%d bytes of text", len(text))
	}
}

// TestCommentsReachAsFarAsWhatStartsBelowThem holds the last line of a listing: of the nodes that start in one place,
// the one that ends last; its own line where nothing starts below; and for revive the nearest enable of its rule or of
// every rule.
func TestCommentsReachAsFarAsWhatStartsBelowThem(t *testing.T) {
	src := `package a

func k() {
	//nolint
	f().
		g()
	//nolint

	//nolint
}

//revive:disable:one
//revive:disable:two
//revive:disable
var a = 1

//revive:enable:two
//revive:enable
//revive:enable:one

//revive:disable:one
`
	var got []string
	for _, c := range commentsOf("a.go", []byte(src)) {
		got = append(got, fmt.Sprintf("%d-%d %s", c.Line, c.EndLine, c.Text))
	}
	want := []string{
		"4-6 //nolint", "7-7 //nolint", "9-9 //nolint",
		"12-18 //revive:disable:one", "13-17 //revive:disable:two", "14-18 //revive:disable", "21-21 //revive:disable:one",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

// TestCommentsStayWithinTheContract holds a comment to the contract's bounds: one past them refuses the answer for every
// file of the request. Past a bound of its keys it is listed with none, for every rule.
func TestCommentsStayWithinTheContract(t *testing.T) {
	read := func(src string) []wire.Comment {
		t.Helper()
		got, err := (&plug{}).Comments(wire.CommentsRequest{Files: []wire.File{{Path: "a.go", Data: wire.Bytes{Data: []byte(src)}}}})
		if err != nil {
			t.Fatal(err)
		}
		return got.Comments
	}
	for why, names := range map[string]string{
		"1025 names":          strings.Repeat("a,", 1025),
		"a name of 513 bytes": strings.Repeat("a", 513),
	} {
		got := read("package a\n\n//nolint:" + names + "\n")
		if len(got) != 1 || len(got[0].Keys) != 0 {
			t.Errorf("%s: %d comments, keys %d", why, len(got), len(got[0].Keys))
		}
	}
	if got := read("package a\n\n//nolint:" + strings.Repeat("a,", 1024) + "\n"); len(got) != 1 || len(got[0].Keys) != 1024 {
		t.Errorf("1024 names: %d comments", len(got))
	}
	got := read("package a\n\n//nolint:" + "a // \xff" + strings.Repeat("x", textBound) + "\n")
	if len(got) != 1 {
		t.Fatalf("%d comments", len(got))
	}
	if sent, err := json.Marshal(got[0].Text); err != nil || len(sent)-2 > textBound {
		t.Errorf("a bad byte: %d bytes sent, %v", len(sent)-2, err)
	}
}
