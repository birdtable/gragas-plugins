package main

import (
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A made folder that the config ignores as a whole is not told at all, so its two prints change nothing: ESLint prints
// undefined for both. They are left out only where the text shows that and nothing else about the folder, and any doubt
// keeps them.

// unprobed are the folders whose prints can be left out.
var unprobed = []string{"dist/", "coverage/", ".cache/"}

var (
	// exportedAt is where the config's own list starts.
	exportedAt = regexp.MustCompile(`\bexport\s+default\b|\bmodule\s*\.\s*exports\s*=`)
	// listCall is a call that hands its objects to the list as they are.
	listCall = regexp.MustCompile(`(?:\bdefineConfig|\btseslint\s*\.\s*config)\s*$`)
	// onlyCall is such a call and nothing else.
	onlyCall = regexp.MustCompile(`^(?:defineConfig|tseslint\s*\.\s*config)$`)
	// ignoreSource is a helper that takes ignore patterns from a file, which can bring a part of a folder back.
	ignoreSource = regexp.MustCompile(`(?i)ignorefile|gitignore|ignorepattern`)
	// builtImport is the name a config gives the built file's list.
	builtImport = regexp.MustCompile(`\bimport\s+([A-Za-z_$][A-Za-z0-9_$]*)\s+from\s*["']` + regexp.QuoteMeta(builtTarget) + `["']`)
	spreadKey   = regexp.MustCompile(`^\s*\.\.\.`)
	plainKey    = regexp.MustCompile(`^\s*(?:[A-Za-z_$][A-Za-z0-9_$]*|"[^"\\]*"|'[^'\\]*')\s*:`)
	ownFiles    = regexp.MustCompile(`^\s*(?:files|"files"|'files')\s*:`)
	extendsKey  = regexp.MustCompile(`^\s*(?:extends|"extends"|'extends')\s*:`)
	objectKey   = regexp.MustCompile(`^\s*(?:ignores|name|"ignores"|"name"|'ignores'|'name')\s*:`)
)

// probedFolders is folders, without each made folder that the config ignores as a whole.
func probedFolders(config []wire.Config) []string {
	return slices.Clone(probedFoldersOf.of(config))
}

var probedFoldersOf = &perConfig[[]string]{f: func(config []wire.Config) []string {
	return slices.DeleteFunc(folders(config), func(dir string) bool {
		return slices.Contains(unprobed, dir) && ignoredAsAWhole(config, strings.TrimSuffix(dir, "/"))
	})
}}

// globalIgnores is what a config's text tells of its global ignores, whichever folder is asked of.
type globalIgnores struct {
	// read is false where something in the text may bring an ignored folder back unseen.
	read       bool
	text, code string
	// global are the spans of the lists of patterns of the global ignores, and opens where each of those starts
	global [][2]int
	opens  []int
	quoted [][]int
}

var globalIgnoresOf = remembered(readGlobalIgnores)

// ignoredAsAWhole says whether the one config's text ignores the folder of that name as a whole in a global ignore, and
// names it nowhere else.
func ignoredAsAWhole(config []wire.Config, name string) bool {
	if len(config) != 1 || config[0].Data == nil {
		return false
	}
	g := globalIgnoresOf(written(config[0]))
	if !g.read {
		return false
	}
	text := g.text
	mention := regexp.MustCompile(`(?:^|[/!{,(|])` + regexp.QuoteMeta(name) + `(?:$|[/},)|])`)
	whole := regexp.MustCompile(`^(?:\./)?(?:\*\*/)?` + regexp.QuoteMeta(name) + `(?:/(?:\*\*)?)?$`)
	// first is the first global ignore that names the folder: in a flat list a later pattern wins
	first := -1
	for _, at := range g.quoted {
		s := text[at[0]+1 : at[1]-1]
		// an escape can spell a negation
		if strings.HasPrefix(s, "!") || strings.Contains(s, `\`) {
			return false
		}
		if !mention.MatchString(s) {
			continue
		}
		in := slices.IndexFunc(g.global, func(span [2]int) bool { return span[0] <= at[0] && at[1] <= span[1] })
		if in < 0 || !whole.MatchString(s) {
			return false
		}
		if first < 0 {
			first = g.opens[in]
		}
	}
	return first >= 0 && knownAfter(g.code, text, first)
}

// readGlobalIgnores reads the global ignores of a config's text, its comments blanked.
func readGlobalIgnores(text string) globalIgnores {
	code := masked(text)
	if basePath.MatchString(text) || shorthand.MatchString(code) || ignoreSource.MatchString(code) ||
		len(unfollowedKeys(text)) > 0 || len(htmlComments(text)) > 0 {
		return globalIgnores{}
	}
	// global are the spans of the lists of patterns of the global ignores
	var global [][2]int
	// opens is where each global ignore starts
	var opens []int
	for _, at := range scopeAt.FindAllStringIndex(text, -1) {
		if strings.HasPrefix(text[at[0]:], "files") {
			continue
		}
		list := listed(text[at[1]:])
		// an ignore that is not written out as a list or a text may hold anything
		if list == "" || strings.Trim(overLexemes(list, unbuilt), "[], \t\r\n") != "" {
			return globalIgnores{}
		}
		after := strings.TrimLeft(text[at[1]+len(list):], " \t\r\n")
		if after != "" && !strings.ContainsRune(",})]", rune(after[0])) {
			return globalIgnores{}
		}
		if strings.HasPrefix(text[at[0]:], "globalIgnores") {
			if inList(code, at[0]) {
				global, opens = append(global, [2]int{at[1], at[1] + len(list)}), append(opens, at[0])
			}
			continue
		}
		from, to, ok := enclosing(code, at[0])
		if ok && inList(code, from) && onlyIgnores(code, text, from, to) {
			global, opens = append(global, [2]int{at[1], at[1] + len(list)}), append(opens, from)
		}
	}
	return globalIgnores{read: true, text: text, code: code, global: global, opens: opens, quoted: quoted.FindAllStringSubmatchIndex(text, -1)}
}

// inList says whether what stands at at is an item of the config's own list: after the export, inside nothing but
// brackets and the calls that hand their objects on.
func inList(code string, at int) bool {
	export := exportedAt.FindStringIndex(code)
	if export == nil || at < export[1] {
		return false
	}
	var open []int
	for i := export[1]; i < at; i++ {
		switch code[i] {
		case '{', '[', '(':
			open = append(open, i)
		case '}', ']', ')':
			if len(open) == 0 {
				return false
			}
			open = open[:len(open)-1]
		}
	}
	return !slices.ContainsFunc(open, func(i int) bool {
		return code[i] == '{' || code[i] == '(' && !listCall.MatchString(code[:i])
	})
}

// knownAfter says whether nothing after at in the exported list can bring a part of an ignored folder back unseen. A
// negated pattern that is written out is refused before, so what is left is what the config takes from elsewhere.
func knownAfter(code, text string, at int) bool {
	export := exportedAt.FindStringIndex(code)
	open := export[1] + strings.IndexAny(code[export[1]:], "{[(")
	if open < export[1] {
		return false
	}
	// anything else before the list may choose another one
	call := code[open] == '('
	if head := strings.TrimSpace(code[export[1]:open]); head != "" && (!call || !onlyCall.MatchString(head)) {
		return false
	}
	end := closing(code, open)
	if end < 0 || strings.Trim(code[end+1:], "; \t\r\n") != "" {
		return false
	}
	return knownItems(code, text, open, end, at, call)
}

// knownItems is knownAfter for the items of the list, or of the call's arguments, between open and end. A call reads
// extends, where a global ignore gets no files of the object's, and a spread can bring one.
func knownItems(code, text string, open, end, at int, call bool) bool {
	rulebook := rulebookName(code, text)
	for _, item := range commaSpans(code, open, end) {
		from, to := item[0], item[1]
		from += len(code[from:to]) - len(strings.TrimLeft(code[from:to], " \t\r\n"))
		to = from + len(strings.TrimRight(code[from:to], " \t\r\n"))
		if from == to || to <= at || strings.HasPrefix(code[from:to], "globalIgnores") {
			continue
		}
		s := code[from:to]
		inner := from + strings.IndexAny(s+"{", "{[(")
		whole := inner < to && closing(code, inner) == to-1
		switch {
		case whole && code[inner] == '{' && inner == from:
			// the ignores object itself, and any object before it in the same item
			if from <= at {
				continue
			}
			var spread, files bool
			for _, key := range commaSpans(code, from, to-1) {
				k := text[key[0]:key[1]]
				switch {
				case strings.TrimSpace(k) == "":
				case spreadKey.MatchString(k):
					spread = true
				case !plainKey.MatchString(k) || extendsKey.MatchString(k):
					return false
				case ownFiles.MatchString(k):
					files = true
				}
			}
			if spread && (call || !files) {
				return false
			}
		case whole && (code[inner] == '[' && inner == from || code[inner] == '(' && listCall.MatchString(code[:inner])):
			if !knownItems(code, text, inner, to-1, at, call || code[inner] == '(') {
				return false
			}
		case rulebook == "" || s != "..."+rulebook:
			return false
		}
	}
	return true
}

// commaSpans are the spans between the commas of the brackets that open at open and close at end.
func commaSpans(code string, open, end int) [][2]int {
	var out [][2]int
	depth, start := 0, open+1
	for i := open + 1; i <= end; i++ {
		switch c := code[i]; {
		case i < end && strings.IndexByte("{[(", c) >= 0:
			depth++
		case i < end && strings.IndexByte("}])", c) >= 0:
			depth--
		case depth == 0 && (i == end || c == ','):
			out = append(out, [2]int{start, i})
			start = i + 1
		}
	}
	return out
}

// rulebookName is the name of the built file's list, where the config only imports, spreads and searches it: any other
// use could change it.
func rulebookName(code, text string) string {
	m := builtImport.FindStringSubmatch(text)
	if m == nil {
		return ""
	}
	name := regexp.QuoteMeta(m[1])
	all := regexp.MustCompile(`(?:^|[^A-Za-z0-9_$])` + name + `(?:$|[^A-Za-z0-9_$])`)
	known := regexp.MustCompile(`(?:\bimport\s+` + name + `\s|\.\.\.` + name + `\s*[,\])]|(?:^|[^A-Za-z0-9_$.])` + name + `\.findLast\()`)
	if len(all.FindAllString(code, -1)) != len(known.FindAllString(code, -1)) {
		return ""
	}
	return m[1]
}

// onlyIgnores says whether the object between from and to holds ignores and at most a name, each written as a key.
func onlyIgnores(code, text string, from, to int) bool {
	depth, start := 0, from+1
	for i := from + 1; i <= to; i++ {
		switch c := code[i]; {
		case i < to && strings.IndexByte("{[(", c) >= 0:
			depth++
		case i < to && strings.IndexByte("}])", c) >= 0:
			depth--
		case depth == 0 && (i == to || c == ','):
			if item := text[start:i]; strings.TrimSpace(item) != "" && !objectKey.MatchString(item) {
				return false
			}
			start = i + 1
		}
	}
	return true
}
