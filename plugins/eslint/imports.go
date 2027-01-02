package main

import (
	"errors"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// A read of a project's config takes the files that config imports by a relative path, in the config's own folder or
// below it. Which they are is read from the code alone: comments, texts and regular expressions name none.

var (
	// importedText is an import, an export from, or a call of import or require with one text, which stands in the code
	// as its number between two signs no source holds.
	importedText = regexp.MustCompile("(?:^|[^.\\w$]|\\.\\.\\.|\\bmodule\\s*\\.\\s*)(?:(?:from|import)\\s*\x00([0-9]+)\x00|(?:import|require)\\s*\\(\\s*\x00([0-9]+)\x00\\s*,?\\s*\\))")
	// called is a call of import or require, whatever it is given.
	called = regexp.MustCompile(`(?:^|[^.\w$]|\.\.\.|\bmodule\s*\.\s*)(?:import|require)\s*\(`)
	// substituted is a call of import or require inside a template text.
	substituted = regexp.MustCompile(`\$\{[^}]*\b(?:import|require)\s*\(`)
)

// readSigns are the signs of a path that a read step or JavaScript reads as more than themselves.
const readSigns = `*?[]{}\!#%`

var errNotLiteral = errors.New("it imports or requires what is not one literal text, so which file is meant is not known")

// imported is the files that the code of the file from, a path below the config's folder or "" for the config itself,
// imports by a relative path: each as a path below that folder, sorted. A package and the built file are not among them.
func imported(from, code string) ([]string, error) {
	var texts []string
	within := false
	flat := overLexemes(code, func(s string) string {
		switch {
		case comment(s) || s[0] == '/':
			return " "
		case s[0] == '`' && strings.Contains(s, "${"):
			within = within || substituted.MatchString(s)
			return " . "
		}
		texts = append(texts, s[1:len(s)-1])
		return "\x00" + strconv.Itoa(len(texts)-1) + "\x00"
	})
	found := importedText.FindAllStringSubmatch(flat, -1)
	literalCalls := 0
	var out []string
	for _, m := range found {
		if strings.Contains(m[0], "(") {
			literalCalls++
		}
		n, _ := strconv.Atoi(m[1] + m[2])
		file, err := importedFile(from, texts[n])
		if err != nil {
			return nil, err
		}
		if file != "" {
			out = append(out, file)
		}
	}
	if within || len(called.FindAllString(flat, -1)) > literalCalls {
		return nil, errNotLiteral
	}
	slices.Sort(out)
	return slices.Compact(out), nil
}

// importedFile is the file a specifier of from names below the config's folder, or "" where it names none that is read
// as the project's: a package, or the built file, which has its own read.
func importedFile(from, spec string) (string, error) {
	refused := func(why string) (string, error) { return "", fmt.Errorf("it imports %q, %s", spec, why) }
	switch {
	case from == "" && spec == builtTarget:
		return "", nil
	case from == "" && strings.HasPrefix(spec, "../") && strings.HasSuffix(spec, builtTarget[1:]):
		return refused("the built file from above its folder, and only what is in the config's own folder is read")
	case strings.HasPrefix(spec, "/"), strings.HasPrefix(spec, "file:"):
		return refused("an absolute path, and only what is in the config's own folder is read")
	case strings.HasPrefix(spec, "#"):
		return refused("an import of package.json, which is not followed")
	case spec != "." && spec != ".." && !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../"):
		return "", nil
	case strings.ContainsAny(spec, readSigns):
		return refused("whose path holds a sign that is read as more than itself")
	}
	file := path.Join(path.Dir(from), spec)
	if file == "." || file == ".." || strings.HasPrefix(file, "../") {
		return refused("which leads out of the config's folder")
	}
	for _, step := range strings.Split(folded(file), "/") {
		switch step {
		case "node_modules":
			return refused("a file of installed packages, which is read by the package's name alone")
		case ".gragas":
			return refused("a file below .gragas, where only the built file is read")
		}
	}
	return file, nil
}
