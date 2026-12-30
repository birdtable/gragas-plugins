package main

import (
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/scratch"
)

// stripComments drops the `# <package>` lines go vet prints between the objects of its report.
func stripComments(s string) string {
	var b strings.Builder
	for _, l := range strings.SplitAfter(s, "\n") {
		if !strings.HasPrefix(l, "#") {
			b.WriteString(l)
		}
	}
	return b.String()
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

// cut is path without the scratch folder. Where the folder is a Windows one, with a drive letter or a share name, \ is
// read as / in both before the cut: the request names the folder with / and go prints \. A path that is not under the
// folder is as it was.
func cut(path, dir string) string {
	d := strings.ReplaceAll(dir, `\`, "/")
	if !strings.HasPrefix(d, "//") && (len(d) < 2 || d[1] != ':') {
		return scratch.Path(path, dir)
	}
	p := strings.ReplaceAll(path, `\`, "/")
	if at := scratch.Path(p, d); at != p {
		return at
	}
	return path
}

// position splits a posn of the report, file:line:column with the file in the scratch folder, into the project's path,
// the line and the column. A posn that does not read has line 0 and keeps its text as the path.
func position(posn, dir string) (string, int, int) {
	rest, col, ok := cutLast(posn)
	if !ok {
		return cut(posn, dir), 0, 0
	}
	file, line, ok := cutLast(rest)
	if !ok {
		return cut(rest, dir), col, 0
	}
	return cut(file, dir), line, col
}

// cutLast cuts the number after the last colon of s.
func cutLast(s string) (string, int, bool) {
	i := strings.LastIndexByte(s, ':')
	if i < 0 {
		return s, 0, false
	}
	n, err := strconv.Atoi(s[i+1:])
	if err != nil || n < 0 {
		return s, 0, false
	}
	return s[:i], n, true
}

// isMajor is whether s is a major version path element: v2, v10.
func isMajor(s string) bool {
	if len(s) < 2 || s[0] != 'v' {
		return false
	}
	for _, c := range s[1:] {
		if c < '0' || c > '9' {
			return false
		}
	}
	return true
}

// within is whether a decision of folders holds for the whole of folder: no folder is everywhere, and one above or the
// folder itself holds it.
func within(folders []string, folder string) bool {
	return len(folders) == 0 || slices.ContainsFunc(folders, func(f string) bool { return f == "" || f == folder || strings.HasPrefix(folder, f+"/") })
}

// below is the folders of a decision that lie under folder.
func below(folders []string, folder string) []string {
	var out []string
	for _, f := range folders {
		if f != folder && (folder == "" || strings.HasPrefix(f, folder+"/")) {
			out = append(out, f)
		}
	}
	return out
}

// at is the folders of a not-done of one package: none for the root, which is everywhere.
func at(folder string) []string {
	if folder == "" {
		return nil
	}
	return []string{folder}
}
