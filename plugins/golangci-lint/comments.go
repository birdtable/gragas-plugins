package main

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

var (
	// nolintWord is golangci-lint's own test of a comment with its leading slashes and spaces cut.
	nolintWord = regexp.MustCompile(`^nolint( |:|$)`)
	reviveWord = regexp.MustCompile(`^//\s*revive:(enable|disable)(-line|-next-line)?(?::(\S+))?(\s|$)`)
	// godoclintWord is godoclint 0.11.4's own: it takes the comment anywhere in a line.
	godoclintWord = regexp.MustCompile(`//godoclint:disable`)
)

// Comments lists the comments golangci-lint 2.15.0 obeys: //nolint, and those of revive, gosec, gocyclo, gocognit,
// iface, godoclint and exhaustive. Each runs from its own line to the last line it switches a rule off in.
func (p *plug) Comments(r wire.CommentsRequest) (wire.CommentsResponse, error) {
	var out wire.CommentsResponse
	for _, f := range r.Files {
		if strings.HasSuffix(f.Path, ".go") {
			out.Comments = append(out.Comments, commentsOf(f.Path, f.Data.Raw())...)
		}
	}
	return out, nil
}

func commentsOf(name string, src []byte) []wire.Comment {
	// A byte that is no UTF-8 is written as U+FFFD, three bytes: texts and keys are measured after that.
	src = bytes.ToValidUTF8(src, []byte("\ufffd"))
	fset := token.NewFileSet()
	// A file that does not parse still gives the comments read before its fault.
	file, _ := parser.ParseFile(fset, name, src, parser.ParseComments|parser.SkipObjectResolution)
	if file == nil {
		return nil
	}
	at := func(pos token.Pos) token.Position { return fset.PositionFor(pos, false) }
	// below is, for each place a node starts at, the last line any node starting there ends in. The tree is walked
	// once: a call's time is for all its files together.
	below := map[[2]int]int{}
	ast.Inspect(file, func(n ast.Node) bool {
		if n != nil {
			from := at(n.Pos())
			place := [2]int{from.Line, from.Column}
			below[place] = max(below[place], at(n.End()).Line)
		}
		return true
	})
	// covered is the last line of what the comment group covers: a node that starts on the line after it, in its
	// column, and otherwise its own lines.
	covered := func(g *ast.CommentGroup) int {
		end := at(g.End()).Line
		return max(end, below[[2]int{end + 1, at(g.Pos()).Column}])
	}
	// tied is the last line of what gosec and exhaustive hold the group to: the nodes go/ast ties it to.
	ties := map[*ast.CommentGroup]int{}
	for n, groups := range ast.NewCommentMap(fset, file, file.Comments) {
		for _, g := range groups {
			ties[g] = max(ties[g], at(n.End()).Line)
		}
	}
	tied := func(g *ast.CommentGroup) int { return max(at(g.End()).Line, ties[g]) }
	var out []wire.Comment
	add := func(c *ast.Comment, to int, keys []string) {
		out = append(out, wire.Comment{Path: name, Line: at(c.Pos()).Line, EndLine: to, Keys: keys, Text: cut(c.Text)})
	}
	lastLine := at(file.FileEnd).Line
	enabled := enabledAt(fset, file.Comments)
	lines := strings.Split(string(src), "\n")
	for _, g := range file.Comments {
		for _, c := range g.List {
			if text := strings.TrimLeft(c.Text, "/ "); nolintWord.MatchString(text) {
				add(c, covered(g), nolintKeys(text))
			}
			if strings.Contains(c.Text, "#nosec") || strings.HasPrefix(c.Text, "//gosec:disable") {
				add(c, tied(g), []string{"gosec"})
			}
			if strings.HasPrefix(c.Text, "//exhaustive:ignore") {
				add(c, tied(g), []string{"exhaustive"})
			}
			if strings.HasPrefix(c.Text, "//gocyclo:") && strings.TrimSpace(strings.TrimPrefix(c.Text, "//gocyclo:")) == "ignore" {
				add(c, covered(g), []string{"gocyclo"})
			}
			if c.Text == "//gocognit:ignore" {
				add(c, covered(g), []string{"gocognit"})
			}
			if text := strings.TrimSpace(c.Text); text == "//iface:ignore" || strings.HasPrefix(text, "//iface:ignore=") {
				add(c, covered(g), []string{"iface"})
			}
			if godoclintWord.MatchString(c.Text) {
				to := covered(g)
				// A group at the left margin with an empty line or the file's end below it is for the whole file.
				if at(g.Pos()).Column == 1 && emptyBelow(lines, at(g.End()).Line) {
					to = lastLine
				}
				add(c, to, []string{"godoclint"})
			}
			if m := reviveWord.FindStringSubmatch(c.Text); m != nil && m[1] == "disable" {
				line := at(c.Pos()).Line
				switch m[2] {
				case "-line":
					add(c, line, []string{"revive"})
				case "-next-line":
					add(c, line+1, []string{"revive"})
				default:
					to, ok := enabled[c]
					if !ok {
						to = lastLine
					}
					add(c, to, []string{"revive"})
				}
			}
		}
	}
	return out
}

// mostKeys and keyBound are the most keys a comment holds in the contract, and the most bytes of one.
const (
	mostKeys = 1024
	keyBound = 512
)

// textBound is the most a comment's text holds in the contract: past it the answer for every file is refused.
const textBound = 4096

// cut is text within the contract's bound, ending at a whole character.
func cut(text string) string {
	if len(text) <= textBound {
		return text
	}
	n := textBound
	for n > 0 && !utf8.RuneStart(text[n]) {
		n--
	}
	return text[:n]
}

// emptyBelow is whether no line of the file follows line, or the one that does is empty.
func emptyBelow(lines []string, line int) bool {
	return len(lines) <= line || lines[line] == "" || lines[line] == "\r"
}

// enabledAt is, for each //revive:disable that a //revive:enable ends, the line of the nearest one below it: one of
// the same rules or of every rule. The comments are read once, from the last one up.
func enabledAt(fset *token.FileSet, groups []*ast.CommentGroup) map[*ast.Comment]int {
	out, next := map[*ast.Comment]int{}, map[string]int{}
	for _, g := range slices.Backward(groups) {
		for _, c := range slices.Backward(g.List) {
			m := reviveWord.FindStringSubmatch(c.Text)
			switch {
			case m == nil:
			case m[1] == "enable":
				next[m[3]] = fset.PositionFor(c.Pos(), false).Line
			default:
				every, named := next[""], next[m[3]]
				if every == 0 || named != 0 && named < every {
					every = named
				}
				if every != 0 {
					out[c] = every
				}
			}
		}
	}
	return out
}

// nolintKeys are the linters a nolint comment names, none for every linter.
func nolintKeys(text string) []string {
	// The tool takes this before it splits the list: whatever follows, it is every linter.
	if strings.HasPrefix(text, "nolint:all") {
		return nil
	}
	rest, ok := strings.CutPrefix(text, "nolint:")
	if !ok {
		return nil
	}
	rest, _, _ = strings.Cut(rest, "//")
	var keys []string
	for item := range strings.SplitSeq(rest, ",") {
		name := strings.ToLower(strings.TrimSpace(item))
		if name == "all" {
			return nil
		}
		if name != "" {
			keys = append(keys, name)
		}
	}
	// Past a bound of the contract's keys the comment is listed for every linter, which only lists wider.
	if len(keys) > mostKeys || slices.ContainsFunc(keys, func(k string) bool { return len(k) > keyBound }) {
		return nil
	}
	return keys
}
