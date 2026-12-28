package main

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// elsewhere.go is which expressions of the config's list are followed whole. Anything else may switch a rule off for
// some files, which no print shows, so compare names it and calls nothing beside it covered.

var (
	// moduleWord and exportsWord are the two words of a CommonJS export.
	moduleWord  = regexp.MustCompile(`\bmodule\b`)
	exportsWord = regexp.MustCompile(`\bexports\b`)
	exportRoot  = regexp.MustCompile(`\bexport\s+default\b|\bmodule\s*\.\s*exports\s*=`)
	imports     = regexp.MustCompile(`\bimport\s+([A-Za-z_$][\w$]*)?\s*,?\s*(\{[^{}]*\}|\*\s*as\s+[A-Za-z_$][\w$]*)?\s*from\s*["']([^"'\n]+)["']`)
	required    = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*|\{[^{}]*\})\s*=\s*require\(\s*["']([^"'\n]+)["']\s*\)`)
	declared    = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*`)
	statement   = regexp.MustCompile(`;|\n\s*(?:const|let|var|export|import|module)\b`)
	// handsOn are the calls that give their arguments back as the config's list.
	handsOn = map[string]string{"defineConfig": "eslint/config", "globalIgnores": "eslint/config", "tseslint.config": "typescript-eslint"}

	nameAlone  = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	callOf     = regexp.MustCompile(`^([A-Za-z_$][\w$]*(?:\s*\.\s*[A-Za-z_$][\w$]*)*)\s*\(`)
	exemptSet  = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*\.\s*configs\s*\.\s*(?:recommended|all)$`)
	setChanged = regexp.MustCompile(`\.\s*configs\s*\.\s*(?:recommended|all)\s*[.\[=]`)
	required1  = regexp.MustCompile(`^require\s*\(\s*["']([^"'\n]+)["']\s*\)$`)
	keyedBy    = regexp.MustCompile(`^(?:([A-Za-z_$][\w$]*)|"([^"\\\n]*)"|'([^'\\\n]*)')\s*:`)
	atom       = regexp.MustCompile("^(?:\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`[^`$\\\\]*`|-?\\d+(?:\\.\\d+)?|true|false|null)$")
)

// outside walks what a config exports and collects what it does not follow.
type outside struct {
	text, code string
	from       map[string]string
	local      map[string]int
	found      []string
}

// notFollowed is each expression of an ESLint config file's list that is not followed whole. Followed are: a list and
// an object literal with plain keys, a local that is one and is named nowhere else, the placed file, @eslint/js
// 10.0.1's recommended and all, which name no files and switch nothing off, and defineConfig, tseslint.config and
// globalIgnores around those.
func notFollowed(config []wire.Config) []string {
	var found []string
	for _, f := range config {
		if f.Data == nil || !strings.HasPrefix(path.Base(f.Path), "eslint.config.") {
			continue
		}
		text := plainKeys(written(f))
		o := outside{text: text, code: masked(text), from: map[string]string{}, local: map[string]int{}}
		o.names()
		if root := exportRoot.FindStringIndex(o.code); root != nil {
			o.element(root[1], o.end(root[1]))
			// Only the first export is followed, so any other place that names it may change it.
			if strings.HasPrefix(o.code[root[0]:], "module") && (len(moduleWord.FindAllString(o.code, -1)) > 1 || len(exportsWord.FindAllString(o.code, -1)) > 1) {
				o.found = append(o.found, "module.exports, which is named more than once")
			}
			if setChanged.MatchString(o.code) {
				o.found = append(o.found, "a set of @eslint/js that is changed or read in part")
			}
		} else {
			o.found = append(o.found, "what the file exports")
		}
		found = append(found, o.found...)
	}
	slices.Sort(found)
	return slices.Compact(found)
}

func (o *outside) names() {
	for _, m := range imports.FindAllStringSubmatch(o.text, -1) {
		for _, name := range boundBy(m[1] + "," + m[2]) {
			o.from[name] = m[3]
		}
	}
	for _, m := range required.FindAllStringSubmatch(o.text, -1) {
		for _, name := range boundBy(m[1]) {
			o.from[name] = m[2]
		}
	}
	for _, at := range declared.FindAllStringSubmatchIndex(o.code, -1) {
		if name := o.code[at[2]:at[3]]; o.from[name] == "" {
			o.local[name] = at[1]
		}
	}
}

// boundBy is the names an import's clause or a pattern of require binds.
func boundBy(clause string) []string {
	var out []string
	for _, part := range strings.Split(strings.NewReplacer("{", ",", "}", ",").Replace(clause), ",") {
		words := strings.Fields(strings.ReplaceAll(part, ":", " "))
		if len(words) > 0 {
			out = append(out, words[len(words)-1])
		}
	}
	return out
}

// end is where the statement that goes on at from ends.
func (o *outside) end(from int) int {
	depth := 0
	for i := from; i < len(o.code); i++ {
		switch o.code[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case ';', '\n':
			if at := statement.FindStringIndex(o.code[i:]); depth == 0 && at != nil && at[0] == 0 {
				return i
			}
		}
	}
	return len(o.code)
}

// items are the spans between the commas of code[from:to], each trimmed, the empty ones left out.
func (o *outside) items(from, to int) [][2]int {
	var out [][2]int
	add := func(a, b int) {
		if a, b = o.trim(a, b); a < b {
			out = append(out, [2]int{a, b})
		}
	}
	depth, start := 0, from
	for i := from; i < to; i++ {
		switch o.code[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case ',':
			if depth == 0 {
				add(start, i)
				start = i + 1
			}
		}
	}
	add(start, to)
	return out
}

func (o *outside) trim(from, to int) (int, int) {
	for from < to && strings.IndexByte(" \t\r\n", o.code[from]) >= 0 {
		from++
	}
	for to > from && strings.IndexByte(" \t\r\n;", o.code[to-1]) >= 0 {
		to--
	}
	return from, to
}

// inside is the items of code[from:to] where it is one bracket that opens with open and closes at its end.
func (o *outside) inside(from, to int, open byte) ([][2]int, bool) {
	if o.code[from] != open || closing(o.code, from) != to-1 {
		return nil, false
	}
	return o.items(from+1, to-1), true
}

// say names an expression that is not followed, and where its name comes from.
func (o *outside) say(from, to int) {
	said := strings.Join(strings.Fields(o.text[from:to]), " ")
	if len(said) > 80 {
		said = strings.ToValidUTF8(said[:80], "") + "..."
	}
	if pkg := o.from[word.FindString(o.code[from:to])]; pkg != "" {
		said += " from " + pkg
	}
	o.found = append(o.found, said)
}

func placed(from string) bool {
	return strings.Contains(from, strings.TrimSuffix(placedFiles, "**"))
}

// element reads an expression that stands where an object of the list, or a list of them, does.
func (o *outside) element(from, to int) {
	from, to = o.trim(from, to)
	if from >= to {
		return
	}
	code := o.code[from:to]
	if strings.HasPrefix(code, "...") {
		at, _ := o.trim(from+3, to)
		if at < to && (o.code[at] == '[' || nameAlone.MatchString(o.code[at:to]) && placed(o.from[o.code[at:to]])) {
			o.element(at, to)
		} else {
			o.say(from, to)
		}
		return
	}
	if items, ok := o.inside(from, to, '['); ok {
		for _, item := range items {
			o.element(item[0], item[1])
		}
		return
	}
	if items, ok := o.inside(from, to, '{'); ok {
		for _, item := range items {
			o.member(item[0], item[1])
		}
		return
	}
	if m := required1.FindStringSubmatch(o.text[from:to]); m != nil && placed(m[1]) {
		return
	}
	if m := exemptSet.FindStringSubmatch(code); m != nil && o.from[m[1]] == "@eslint/js" {
		return
	}
	if m := callOf.FindStringSubmatch(code); m != nil {
		callee := strings.Join(strings.Fields(m[1]), "")
		head := word.FindString(callee)
		open := from + len(m[0]) - 1
		if _, mine := o.local[head]; !mine && handsOn[callee] != "" && (o.from[head] == handsOn[callee] || o.from[head] == "") && closing(o.code, open) == to-1 {
			// globalIgnores is handed patterns, which ignoredBeside reads.
			if callee == "globalIgnores" {
				return
			}
			for _, item := range o.items(open+1, to-1) {
				o.element(item[0], item[1])
			}
			return
		}
	}
	// A name stands twice: where it is made and here.
	if nameAlone.MatchString(code) && o.mentions(code) == 2 {
		if placed(o.from[code]) {
			return
		}
		if start, ok := o.local[code]; ok {
			a, b := o.trim(start, o.end(start))
			if a < b && (o.code[a] == '{' || o.code[a] == '[') && closing(o.code, a) == b-1 {
				o.element(a, b)
				return
			}
		}
	}
	o.say(from, to)
}

// member reads one item of an object of the list: rules written out, and extends a list that is followed.
func (o *outside) member(from, to int) {
	m := keyedBy.FindStringSubmatch(o.text[from:to])
	if m == nil {
		// A shorthand of another key sets no rule.
		if code := o.code[from:to]; !nameAlone.MatchString(code) || code == "rules" || code == "extends" {
			o.say(from, to)
		}
		return
	}
	switch m[1] + m[2] + m[3] {
	case "rules":
		if at, end := o.trim(from+len(m[0]), to); at >= end || o.code[at] != '{' || !o.literal(at, end) {
			o.say(from, to)
		}
	case "extends":
		o.element(from+len(m[0]), to)
	}
}

// literal says whether an expression is written out whole.
func (o *outside) literal(from, to int) bool {
	from, to = o.trim(from, to)
	if from >= to {
		return false
	}
	if items, ok := o.inside(from, to, '['); ok {
		return !slices.ContainsFunc(items, func(i [2]int) bool { return !o.literal(i[0], i[1]) })
	}
	if items, ok := o.inside(from, to, '{'); ok {
		return !slices.ContainsFunc(items, func(i [2]int) bool {
			m := keyedBy.FindString(o.text[i[0]:i[1]])
			return m == "" || !o.literal(i[0]+len(m), i[1])
		})
	}
	return atom.MatchString(o.text[from:to])
}

// word is a name in code.
var word = regexp.MustCompile(`[A-Za-z_$][\w$]*`)

// mentions is how often a name stands in the config's code, a member of another object apart.
func (o *outside) mentions(name string) int {
	n := 0
	for _, at := range word.FindAllStringIndex(o.code, -1) {
		before := o.code[:at[0]]
		member := strings.HasSuffix(before, ".") && !strings.HasSuffix(before, "...")
		if o.code[at[0]:at[1]] == name && !member {
			n++
		}
	}
	return n
}

// keyInQuotes is a rules or extends key written as a text or as a computed one.
var keyInQuotes = regexp.MustCompile("([{,]\\s*)(?:\\[\\s*)?[\"'`](rules|extends)[\"'`](?:\\s*\\])?(\\s*:)")

// plainKeys writes each such key plainly, byte for byte, so that the read of the code finds it.
func plainKeys(text string) string {
	return keyInQuotes.ReplaceAllStringFunc(text, func(s string) string {
		m := keyInQuotes.FindStringSubmatch(s)
		width := len(s) - len(m[1]) - len(m[3])
		return m[1] + m[2] + strings.Repeat(" ", width-len(m[2])) + m[3]
	})
}

// ignoredBeside is each pattern unseen names that the config ignores: there a rule is off without being named.
func ignoredBeside(config []wire.Config, whole []string) []string {
	var out []string
	for _, f := range scan(config) {
		for _, at := range f.at {
			if strings.HasPrefix(f.text[at[0]:], "files") {
				continue
			}
			for _, m := range quoted.FindAllStringSubmatch(listed(f.text[at[1]:]), -1) {
				if p := m[1] + m[2] + m[3]; slices.Contains(whole, p) {
					out = append(out, p)
				}
			}
		}
	}
	// A basePath moves what ignores names, so no probe shows what is off there.
	if slices.Contains(whole, "basePath") {
		for _, f := range scan(config) {
			if slices.ContainsFunc(f.at, func(at []int) bool { return !strings.HasPrefix(f.text[at[0]:], "files") }) {
				out = append(out, "basePath")
			}
		}
	}
	for _, name := range whole {
		if strings.HasPrefix(name, "ignores: ") {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}
