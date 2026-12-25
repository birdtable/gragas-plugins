package main

import (
	"fmt"
	"path"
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
		return deeper(strings.TrimPrefix(glob, "**/"), folder, re)
	}
	return "", false
}

// deeper are the paths below folder of the glob **/rest, whose regexp is re: rest may start below the folder, or
// within the folder's own last names. A glob whose first names cannot be held to those answers false.
func deeper(rest, folder, re string) (string, bool) {
	below := regexp.QuoteMeta(folder) + "/"
	out := []string{below + re}
	names, parts := strings.Split(folder, "/"), strings.Split(rest, "/")
	for k := 1; k <= len(names) && k < len(parts); k++ {
		matched := true
		for i, name := range names[len(names)-k:] {
			if strings.Count(parts[i], "{") != strings.Count(parts[i], "}") || parts[i] == "**" {
				return "", false
			}
			one, err := globRegexp(parts[i])
			if err != nil {
				return "", false
			}
			matched = matched && regexp.MustCompile("^(?:"+one+")$").MatchString(name)
		}
		if !matched {
			continue
		}
		tail, err := globRegexp(strings.Join(parts[k:], "/"))
		if err != nil {
			return "", false
		}
		if tail == ".*" {
			return folderRegexp(folder), true
		}
		out = append(out, below+tail)
	}
	return strings.Join(out, "\x00"), true
}

// standsAt is the folder the built file stands in, "" for the root.
func standsAt(r buildRequest) string {
	if r.StandsAt == nil {
		return ""
	}
	return strings.Trim(path.Clean("/"+*r.StandsAt), "/")
}

// counted are the paths of res, which are counted from the root, counted from the folder from: the built file's path
// mode reads them from the folder it stands in.
func counted(from string, res []string) []string {
	if from == "" {
		return res
	}
	names := strings.Split(from, "/")
	var out []string
	for _, all := range res {
		for _, re := range strings.Split(all, "\x00") {
			out = append(out, shortened(names, re))
		}
	}
	return out
}

func shortened(names []string, re string) string {
	// A path at any depth is at any depth from every folder.
	if re == ".*" || strings.HasPrefix(re, "(?:") {
		return re
	}
	for k := len(names); k > 0; k-- {
		rest, ok := strings.CutPrefix(re, regexp.QuoteMeta(strings.Join(names[:k], "/"))+"/")
		switch {
		case !ok:
		case k == len(names) && rest == ".*":
			// Every path below the file's own folder: one that does not start by leaving it.
			return `(?:[^.]|\.[^.]).*`
		default:
			return strings.Repeat(`\.\./`, len(names)-k) + rest
		}
	}
	return strings.Repeat(`\.\./`, len(names)) + re
}

// anyOf is one anchored regexp of the paths of any of res.
func anyOf(res []string) string {
	return "^(?:" + strings.ReplaceAll(strings.Join(res, "|"), "\x00", "|") + ")$"
}
