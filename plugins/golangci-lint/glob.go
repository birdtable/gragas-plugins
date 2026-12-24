package main

import (
	"fmt"
	"regexp"
	"strings"
)

// globRegexp is a glob counted from the repository's root as a regexp of the same paths, without its anchors. `**/`
// is any run of folders, none included, a trailing `**` is everything below, `*` and `?` stay within one name, and
// `{a,b}` is either. A character class is refused: it is read differently from one tool to the next.
func globRegexp(glob string) (string, error) {
	var b strings.Builder
	depth := 0
	for i := 0; i < len(glob); i++ {
		switch c := glob[i]; {
		case strings.HasPrefix(glob[i:], "**/"):
			b.WriteString("(?:[^/]*/)*")
			i += 2
		case strings.HasPrefix(glob[i:], "**"):
			b.WriteString(".*")
			i++
		case c == '*':
			b.WriteString("[^/]*")
		case c == '?':
			b.WriteString("[^/]")
		case c == '{':
			depth++
			b.WriteString("(?:")
		case c == '}' && depth > 0:
			depth--
			b.WriteByte(')')
		case c == ',' && depth > 0:
			b.WriteByte('|')
		case c == '[' || c == ']' || c == '\\':
			return "", fmt.Errorf("the glob %q holds %q, which is not read", glob, string(c))
		default:
			b.WriteString(regexp.QuoteMeta(string(c)))
		}
	}
	if depth != 0 {
		return "", fmt.Errorf("the glob %q does not close its {", glob)
	}
	return b.String(), nil
}

// under is whether the folder a lies in the folder b or is it. "" is the root.
func under(a, b string) bool {
	return b == "" || a == b || strings.HasPrefix(a, b+"/")
}

// overlaps is whether the two folders share a path.
func overlaps(a, b string) bool { return under(a, b) || under(b, a) }

// folderRegexp is every path below the folder.
func folderRegexp(folder string) string {
	if folder == "" {
		return ".*"
	}
	return regexp.QuoteMeta(folder) + "/.*"
}

// within is the glob's paths that lie in the folder, as a regexp. It is exact for a glob that names the folder first
// and for one that starts at any depth, and answers false for any other.
func within(glob, folder string) (string, bool) {
	re, err := globRegexp(glob)
	switch {
	case err != nil:
		return "", false
	case folder == "" || strings.HasPrefix(glob, folder+"/"):
		return re, true
	case strings.HasPrefix(glob, "**/"):
		return regexp.QuoteMeta(folder) + "/" + re, true
	}
	return "", false
}

// anyOf is one anchored regexp of the paths of any of res.
func anyOf(res []string) string { return "^(?:" + strings.Join(res, "|") + ")$" }
