package main

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// elsewhere.go is which whole objects of the config's list are made outside its own text. Such an object may switch a
// rule off for some files, which no print shows, so compare calls nothing beside it covered.

var (
	// moduleWord and exportsWord are the two words of a CommonJS export.
	moduleWord  = regexp.MustCompile(`\bmodule\b`)
	exportsWord = regexp.MustCompile(`\bexports\b`)
	exportRoot  = regexp.MustCompile(`\bexport\s+default\b|\bmodule\s*\.\s*exports\s*=`)
	imports     = regexp.MustCompile(`\bimport\s+([A-Za-z_$][\w$]*)?\s*,?\s*(\{[^{}]*\}|\*\s*as\s+[A-Za-z_$][\w$]*)?\s*from\s*["']([^"'\n]+)["']`)
	required    = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*|\{[^{}]*\})\s*=\s*require\(\s*["']([^"'\n]+)["']\s*\)`)
	declared    = regexp.MustCompile(`\b(?:const|let|var)\s+([A-Za-z_$][\w$]*)\s*=\s*`)
	chainHead   = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
	chainStep   = regexp.MustCompile(`^\s*\??\.\s*[A-Za-z_$][\w$]*`)
	statement   = regexp.MustCompile(`;|\n\s*(?:const|let|var|export|import|module)\b`)
	// handsOn are the calls that give their arguments back as the config's list.
	handsOn = map[string]string{"defineConfig": "eslint/config", "globalIgnores": "eslint/config", "tseslint.config": "typescript-eslint"}
)

// outside walks what a config exports and collects what it takes whole from elsewhere.
type outside struct {
	text, code string
	from       map[string]string
	local      map[string]int
	seen       map[string]bool
	found      []string
}

// takenWhole names each whole object that an ESLint config file takes from elsewhere. The placed built file is
// gragas's own, and @eslint/js 10.0.1's recommended and all name no files and switch nothing off.
func takenWhole(config []wire.Config) []string {
	var found []string
	for _, f := range config {
		if f.Data == nil || !strings.HasPrefix(path.Base(f.Path), "eslint.config.") {
			continue
		}
		text := plainKeys(written(f))
		o := outside{text: text, code: masked(text), from: map[string]string{}, local: map[string]int{}, seen: map[string]bool{}}
		o.names()
		if root := exportRoot.FindStringIndex(o.code); root != nil {
			o.value(root[1], o.end(root[1]))
			// Only the first export is followed, so any other place that names it may change it.
			if strings.HasPrefix(o.code[root[0]:], "module") && (len(moduleWord.FindAllString(o.code, -1)) > 1 || len(exportsWord.FindAllString(o.code, -1)) > 1) {
				o.found = append(o.found, "module.exports is named more than once")
			}
		} else {
			o.found = append(o.found, "what the file exports cannot be followed")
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

// items are the spans between the commas of code[from:to].
func (o *outside) items(from, to int) [][2]int {
	var out [][2]int
	depth, start := 0, from
	for i := from; i < to; i++ {
		switch o.code[i] {
		case '{', '[', '(':
			depth++
		case '}', ']', ')':
			depth--
		case ',':
			if depth == 0 {
				out, start = append(out, [2]int{start, i}), i+1
			}
		}
	}
	return append(out, [2]int{start, to})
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

// value reads an expression that stands where an object of the list, or a list of them, does.
func (o *outside) value(from, to int) {
	from, to = o.trim(from, to)
	if from >= to {
		return
	}
	rest := o.code[from:to]
	if strings.HasPrefix(rest, "...") {
		o.value(from+3, to)
		return
	}
	switch rest[0] {
	case '[', '{', '(':
		end := closing(o.code, from)
		if end < 0 || end >= to {
			break
		}
		for _, item := range o.items(from+1, end) {
			if rest[0] == '{' {
				o.member(item[0], item[1])
			} else {
				o.value(item[0], item[1])
			}
		}
		o.after(end+1, to)
		return
	case '"', '\'', '`':
		o.found = append(o.found, o.text[from:to]+" is named and not written out")
		return
	}
	o.chain(from, to)
}

// member reads one item of an object of the list: a spread and extends bring whole objects in.
func (o *outside) member(from, to int) {
	from, to = o.trim(from, to)
	switch item := o.code[from:to]; {
	case strings.HasPrefix(item, "..."):
		o.value(from+3, to)
	case strings.HasPrefix(item, "extends"):
		if colon := strings.IndexByte(item, ':'); colon >= 0 {
			o.value(from+colon+1, to)
		} else {
			o.chain(from, to)
		}
	}
}

// after reads what follows a value: nothing, or a concat.
func (o *outside) after(from, to int) {
	from, to = o.trim(from, to)
	if from >= to {
		return
	}
	if strings.HasPrefix(o.code[from:to], ".concat(") {
		open := from + len(".concat")
		if end := closing(o.code, open); end >= 0 && end < to {
			for _, item := range o.items(open+1, end) {
				o.value(item[0], item[1])
			}
			o.after(end+1, to)
			return
		}
	}
	o.found = append(o.found, "an expression that cannot be followed")
}

// chain reads a name, its members and a call of it.
func (o *outside) chain(from, to int) {
	name := chainHead.FindString(o.code[from:to])
	if name == "" {
		o.found = append(o.found, "an expression that cannot be followed")
		return
	}
	at := from + len(name)
	for step := chainStep.FindString(o.code[at:to]); step != ""; step = chainStep.FindString(o.code[at:to]) {
		at += len(step)
	}
	full := strings.Join(strings.Fields(o.code[from:at]), "")
	call := strings.HasPrefix(strings.TrimSpace(o.code[at:to]), "(")
	if name == "require" && call {
		if m := quoted.FindStringSubmatch(o.text[at:to]); m != nil {
			o.from["require"] = m[1] + m[2] + m[3]
			o.take(name, "", false)
			return
		}
	}
	if _, mine := o.local[name]; call && handsOn[full] != "" && !mine && (o.from[name] == handsOn[full] || o.from[name] == "") {
		// globalIgnores is handed patterns, which ignoredBeside reads.
		if full == "globalIgnores" {
			return
		}
		open := at + strings.IndexByte(o.code[at:to], '(')
		if end := closing(o.code, open); end >= 0 && end < to {
			for _, item := range o.items(open+1, end) {
				o.value(item[0], item[1])
			}
			o.after(end+1, to)
			return
		}
	}
	switch start, ok := o.local[name]; {
	case o.from[name] != "":
		o.take(name, strings.TrimPrefix(full, name), call || strings.TrimSpace(o.code[at:to]) != "")
	// Something that was not followed comes after the name: a condition, a call.
	case at != to:
		o.found = append(o.found, "an expression that cannot be followed")
	case name == "undefined" || name == "null" || name == "false" || name == "true":
	case ok:
		// Its declaration and this use: any other use could change it.
		// A member's value is not followed: an object can hold another's under any name.
		if at != to || full != name || o.mentions(name) > 2 {
			o.found = append(o.found, name+" is changed or read in part after it is made")
		}
		if !o.seen[name] {
			o.seen[name] = true
			o.value(start, o.end(start))
		}
	// A name that stands once is declared nowhere.
	case o.mentions(name) > 1:
		o.found = append(o.found, name+" is made in a way that cannot be followed")
	}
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

// take notes a whole object that comes under an imported name. more says that something follows the name's members.
func (o *outside) take(name, members string, more bool) {
	from := o.from[name]
	switch {
	case strings.Contains(from, strings.TrimSuffix(placedFiles, "**")):
	case from == "@eslint/js" && !more && (members == ".configs.recommended" || members == ".configs.all"):
	default:
		o.found = append(o.found, name+" comes from "+from)
	}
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
