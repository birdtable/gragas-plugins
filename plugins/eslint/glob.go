package main

import (
	"path"
	"regexp"
	"slices"
	"strings"
)

// glob.go is whether a probed file lies in an entry's scope.

// inScope says whether file lies inside files, where any are given, and outside exempt.
func inScope(files, exempt []string, file string) bool {
	within := func(globs []string) bool {
		return slices.ContainsFunc(globs, func(glob string) bool { return globPattern(glob).MatchString(file) })
	}
	return (len(files) == 0 || within(files)) && !within(exempt)
}

// globPattern is a glob as a pattern: **, *, ? and a list in braces.
func globPattern(glob string) *regexp.Regexp {
	said := strings.NewReplacer(`\*\*/`, `(?:.*/)?`, `\*\*`, `.*`, `\*`, `[^/]*`, `\?`, `[^/]`).Replace(regexp.QuoteMeta(strings.ReplaceAll(strings.TrimPrefix(glob, "./"), `\`, "")))
	said = braces.ReplaceAllStringFunc(said, func(list string) string {
		return "(?:" + strings.ReplaceAll(list[2:len(list)-2], ",", "|") + ")"
	})
	// every other character is quoted
	return regexp.MustCompile("^" + said + "$")
}

// braces is a list in braces, as QuoteMeta writes it.
var braces = regexp.MustCompile(`\\\{[^{}\\]*(?:\\[^{}][^{}\\]*)*\\\}`)

// reachesBelow says whether a file in or below the folder dir can lie in the scope. It says yes where the patterns
// alone do not settle it.
func reachesBelow(files, exempt []string, dir string) bool {
	if slices.ContainsFunc(exempt, func(glob string) bool { return leavesOutAll(glob, dir, "") }) {
		return false
	}
	return len(files) == 0 || slices.ContainsFunc(files, func(glob string) bool { return matchesBelow(glob, dir) })
}

// reachesKindBelow is reachesBelow for the files that end in ext alone, in or below dir, the root as "".
func reachesKindBelow(files, exempt []string, dir, ext string) bool {
	if slices.ContainsFunc(expanded(exempt), func(glob string) bool { return leavesOutAll(glob, dir, ext) }) {
		return false
	}
	return len(files) == 0 || slices.ContainsFunc(expanded(files), func(glob string) bool {
		return canEndIn(glob, ext) && (dir == "" || matchesBelow(glob, dir))
	})
}

// leavesOutAll says whether the exempt glob leaves out every file that ends in ext, every file where ext is "", in
// and below dir.
func leavesOutAll(glob, dir, ext string) bool {
	glob = strings.TrimPrefix(glob, "./")
	for _, every := range []string{"**/*" + ext, "**/*", "**"} {
		if glob == every {
			return true
		}
		folder, ok := strings.CutSuffix(glob, "/"+every)
		for at := dir; ok && at != "." && at != ""; at = path.Dir(at) {
			if globPattern(folder).MatchString(at) {
				return true
			}
		}
	}
	return false
}

// canEndIn says whether glob can match a name that ends in ext.
func canEndIn(glob, ext string) bool {
	name := path.Base(glob)
	wild := strings.LastIndexAny(name, "*?")
	if wild < 0 {
		return strings.HasSuffix(name, ext)
	}
	tail := name[wild+1:]
	return strings.HasSuffix(tail, ext) || strings.HasSuffix(ext, tail)
}

// expanded is globs with each list in braces written out, one glob for each name of it.
func expanded(globs []string) []string {
	var out []string
	for _, glob := range globs {
		open := strings.IndexByte(glob, '{')
		end := strings.IndexByte(glob, '}')
		if open < 0 || end < open {
			out = append(out, glob)
			continue
		}
		for _, name := range strings.Split(glob[open+1:end], ",") {
			out = append(out, expanded([]string{glob[:open] + name + glob[end+1:]})...)
		}
	}
	return out
}

// matchesBelow says whether glob can match a file in or below dir, folder by folder.
func matchesBelow(glob, dir string) bool {
	parts := strings.Split(strings.TrimPrefix(glob, "./"), "/")
	for i, name := range strings.Split(dir, "/") {
		if i >= len(parts) {
			return false
		}
		// ** stands for any depth, and a list in braces with a slash in it is cut apart here
		if strings.Contains(parts[i], "**") || strings.Count(parts[i], "{") != strings.Count(parts[i], "}") {
			return true
		}
		if !globPattern(parts[i]).MatchString(name) {
			return false
		}
	}
	return len(parts) > len(strings.Split(dir, "/"))
}
