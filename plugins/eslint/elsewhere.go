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
	statement   = regexp.MustCompile(`^(?:;|\n\s*(?:const|let|var|export|import|module)\b)`)
	// ended is what may stand after a require for the name to stand for all the file gives.
	ended = regexp.MustCompile(`^[ \t\r]*(?:;|,|$|\n\s*(?:;|$|(?:const|let|var|export|import|module)\b))`)
	// handsOn are the calls that give their arguments back as the config's list.
	handsOn = map[string]string{"defineConfig": "eslint/config", "globalIgnores": "eslint/config", "tseslint.config": "typescript-eslint"}

	nameAlone = regexp.MustCompile(`^[A-Za-z_$][\w$]*$`)
	callOf    = regexp.MustCompile(`^([A-Za-z_$][\w$]*(?:\s*\.\s*[A-Za-z_$][\w$]*)*)\s*\(`)
	exemptSet = regexp.MustCompile(`^([A-Za-z_$][\w$]*)\s*\.\s*configs\s*\.\s*(?:recommended|all)$`)
	required1 = regexp.MustCompile(`^require\s*\(\s*["']([^"'\n]+)["']\s*\)$`)
	keyedBy   = regexp.MustCompile(`^(?:([A-Za-z_$][\w$]*)|"([^"\\\n]*)"|'([^'\\\n]*)')\s*:`)
	atom      = regexp.MustCompile("^(?:\"(?:[^\"\\\\\\n]|\\\\.)*\"|'(?:[^'\\\\\\n]|\\\\.)*'|`[^`$\\\\]*`|-?\\d+(?:\\.\\d+)?|true|false|null)$")
)

// outside walks what a config exports and collects what it does not follow.
type outside struct {
	text, code string
	from       map[string]string
	local      map[string]int
	found      []string
	// whole is the names bound to all a file gives by default. read is the files the config takes in, and wants those
	// of them that a followed expression stands for, which are walked as the config is.
	whole map[string]string
	// part is the names bound to what a require of a file gives with more done to it.
	part  map[string]bool
	read  map[string]bool
	wants []string
	// dir is the config file's folder, from the project's.
	dir string
	// sets counts the sets of @eslint/js taken whole. regs is each name a plugins object registers under a prefix, bare
	// how often a name stands there, and unsure the prefixes registered otherwise; "*" is every prefix.
	sets   int
	regs   [][2]string
	bare   map[string]int
	unsure []string
}

// notFollowed is each expression of an ESLint config file's list that is not followed whole. Followed are: a list and
// an object literal with plain keys, a local that is one and is named nowhere else, the placed file, @eslint/js
// 10.0.1's recommended and all, which name no files and switch nothing off, and defineConfig, tseslint.config and
// globalIgnores around those. A file the config takes in by its default or by require is followed as the config is.
func notFollowed(config, takenIn []wire.Config) (found, unsure []string) {
	read, taken := map[string]bool{}, map[string]wire.Config{}
	var walk []wire.Config
	// a file is the project's config by where it came from: a file it takes in may have a config's name
	for _, f := range config {
		switch {
		case f.Data == nil:
		case strings.HasPrefix(path.Base(f.Path), "eslint.config."):
			walk = append(walk, f)
		default:
			read[f.Path], taken[f.Path] = true, f
		}
	}
	for _, f := range takenIn {
		if f.Data != nil {
			read[f.Path], taken[f.Path] = true, f
		}
	}
	for i := 0; i < len(walk); i++ {
		f := walk[i]
		text := plainKeys(written(f))
		o := outside{dir: path.Dir(f.Path), text: text, code: masked(text), from: map[string]string{}, local: map[string]int{}, bare: map[string]int{}, whole: map[string]string{}, part: map[string]bool{}, read: read}
		o.names()
		if root := exportRoot.FindStringIndex(o.code); root != nil {
			o.element(root[1], o.end(root[1]))
			o.setsUsedOtherwise()
			// Only the first export is followed, so any other place that names it may change it.
			if strings.HasPrefix(o.code[root[0]:], "module") && (len(moduleWord.FindAllString(o.code, -1)) > 1 || len(exportsWord.FindAllString(o.code, -1)) > 1) {
				o.found = append(o.found, "module.exports, which is named more than once")
			}
		} else {
			o.found = append(o.found, "what the file exports")
		}
		found = append(found, o.found...)
		unsure = append(unsure, o.unsurePrefixes()...)
		for _, file := range o.wants {
			// each is walked once, so files that import each other end
			if next, ok := taken[file]; ok {
				walk = append(walk, next)
				delete(taken, file)
			}
		}
	}
	slices.Sort(found)
	slices.Sort(unsure)
	return slices.Compact(found), slices.Compact(unsure)
}

func (o *outside) names() {
	for _, m := range imports.FindAllStringSubmatch(o.text, -1) {
		for _, name := range boundBy(m[1] + "," + m[2]) {
			o.from[name] = m[3]
		}
		if m[1] != "" {
			o.whole[m[1]] = m[3]
		}
	}
	for _, at := range required.FindAllStringSubmatchIndex(o.text, -1) {
		bound, spec := o.text[at[2]:at[3]], o.text[at[4]:at[5]]
		all := ended.MatchString(o.code[at[1]:])
		for _, name := range boundBy(bound) {
			o.from[name] = spec
			if !all && strings.HasPrefix(spec, ".") {
				o.part[name] = true
			}
		}
		if all && nameAlone.MatchString(bound) {
			o.whole[bound] = spec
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
			// asked only where it can end here, and of this place alone: a search on from every line of a long config
			// read the whole of it again each time
			if depth == 0 && statement.MatchString(o.code[i:]) {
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

// placed says whether file, a path from the project's folder, is one gragas places.
func placed(file string) bool {
	return strings.HasPrefix(file, strings.TrimSuffix(placedFiles, "**"))
}

// placedFrom says whether what the config imports as from is a placed file of this project.
func (o *outside) placedFrom(from string) bool {
	return (strings.HasPrefix(from, "./") || strings.HasPrefix(from, "../")) && placed(path.Join(o.dir, from))
}

// placedName says whether name stands for a placed file of this project.
func (o *outside) placedName(name string) bool {
	return !o.part[name] && o.placedFrom(o.from[name])
}

// listedOnly says whether name, beyond where it is made, is only spread or stands as an item of a list: anything else
// done with it may change what the file gave.
func (o *outside) listedOnly(name string) bool {
	q := regexp.QuoteMeta(name)
	spread := regexp.MustCompile(`\.\.\.\s*` + q + `(?:[^\w$.(\[]|$)`)
	item := regexp.MustCompile(`[\[,]\s*` + q + `\s*[,\]]`)
	return o.mentions(name) == 1+len(spread.FindAllString(o.code, -1))+len(item.FindAllString(o.code, -1))
}

// takes says whether spec names a file the config takes in, which is then walked too.
func (o *outside) takes(spec string) bool {
	file := path.Join(o.dir, spec)
	if !strings.HasPrefix(spec, "./") && !strings.HasPrefix(spec, "../") || !o.read[file] {
		return false
	}
	o.wants = append(o.wants, file)
	return true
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
		name, call := o.code[at:to], required1.FindStringSubmatch(o.text[at:to])
		if at < to && (o.code[at] == '[' || call != nil && (o.placedFrom(call[1]) || o.takes(call[1])) ||
			nameAlone.MatchString(name) && o.listedOnly(name) && (o.placedName(name) || o.takes(o.whole[name]))) {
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
	if m := required1.FindStringSubmatch(o.text[from:to]); m != nil && (o.placedFrom(m[1]) || o.takes(m[1])) {
		return
	}
	if m := exemptSet.FindStringSubmatch(code); m != nil && o.from[m[1]] == "@eslint/js" {
		o.sets++
		return
	}
	if m := callOf.FindStringSubmatch(code); m != nil {
		callee := strings.Join(strings.Fields(m[1]), "")
		head := word.FindString(callee)
		open := from + len(m[0]) - 1
		if handsOn[callee] != "" && o.from[head] == handsOn[callee] && closing(o.code, open) == to-1 {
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
		if o.placedName(code) || o.takes(o.whole[code]) {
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

// member reads one item of an object of the list. The keys followed are a closed list, each with what its value may
// be; any other key, such as processor, and any other value is named.
func (o *outside) member(from, to int) {
	m := keyedBy.FindStringSubmatch(o.text[from:to])
	if m == nil {
		// A shorthand of a key that takes no rule from a file.
		if code := o.code[from:to]; code == "plugins" {
			o.unsure = append(o.unsure, "*")
		} else if code != "name" {
			o.say(from, to)
		}
		return
	}
	at, end := o.trim(from+len(m[0]), to)
	followed := at < end
	switch m[1] + m[2] + m[3] {
	case "extends":
		o.element(at, end)
		return
	case "plugins":
		o.registered(at, end)
	case "language":
		followed = followed && ownLanguage.MatchString(o.text[at:end])
	case "name", "basePath", "ignores", "linterOptions", "settings":
		followed = followed && o.literal(at, end)
	case "files":
		// A probe may match a pattern that leaves other files out, and what is set there would read covered.
		followed = followed && o.literal(at, end) && !slices.ContainsFunc(quotedText.FindAllString(o.text[at:end], -1), func(p string) bool { return !followedFiles(p[1 : len(p)-1]) })
	case "rules":
		followed = followed && o.code[at] == '{' && o.literal(at, end)
	case "languageOptions":
		followed = followed && o.language(at, end)
	default:
		followed = false
	}
	if !followed {
		o.say(from, to)
	}
}

// followedFiles says whether a files pattern takes every file of an extension or of a folder, or matches no probe:
// one for a name with a second ending, as *.test.ts is, which only storybook's probes have among them.
func followedFiles(pattern string) bool {
	if everyFile.MatchString(pattern) {
		return true
	}
	m := secondEnding.FindStringSubmatch(pattern)
	return m != nil && m[1] != ".stories"
}

// language says whether a languageOptions object holds no parser but typescript-eslint's and astro-eslint-parser.
func (o *outside) language(from, to int) bool {
	items, ok := o.inside(from, to, '{')
	return ok && !slices.ContainsFunc(items, func(i [2]int) bool {
		m := keyedBy.FindStringSubmatch(o.text[i[0]:i[1]])
		if m == nil {
			return true
		}
		at, end := o.trim(i[0]+len(m[0]), i[1])
		switch m[1] + m[2] + m[3] {
		case "globals":
			return false
		case "ecmaVersion", "sourceType":
			return !o.literal(at, end)
		case "parserOptions":
			return !o.literal(at, end) && !rootedAt.MatchString(o.code[at:end]) && !o.astroOptions(at, end)
		case "parser":
			return !o.typedParser(at, end) && o.from[o.code[at:end]] != astroPackage
		}
		return true
	})
}

var (
	everyFile    = regexp.MustCompile(`^(?:\.?[\w@-][\w@.-]*/)*\*\*(?:/\*(?:\.(?:\w+|\{\w+(?:,\w+)*\}))?)?$`)
	secondEnding = regexp.MustCompile(`^(?:\.?[\w@-][\w@.-]*/|\*\*/)*\*((?:\.[\w-]+)+)\.(?:\w+|\{\w+(?:,\w+)*\})$`)
	// ownLanguage is JavaScript's own, ESLint's default and @eslint/js's.
	ownLanguage = regexp.MustCompile(`^(?:"(?:@|js)/js"|'(?:@|js)/js')$`)
	quotedText  = regexp.MustCompile(`"[^"\n]*"|'[^'\n]*'|` + "`[^`\n]*`")
	parserOf    = regexp.MustCompile(`^[A-Za-z_$][\w$]*\s*\.\s*parser$`)
	// parserOptions that only say where the tsconfig lies.
	rootedAt = regexp.MustCompile(`^\{\s*(?:(?:projectService|tsconfigRootDir|project)\s*:\s*(?:true|import\.meta\.dirname|__dirname|["'][^"'\n]*["'])\s*,?\s*)+\}$`)
)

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

// registered reads a plugins value: each prefix and the name it is registered from.
func (o *outside) registered(from, to int) {
	items, ok := o.inside(from, to, '{')
	if !ok {
		o.unsure = append(o.unsure, "*")
		return
	}
	for _, item := range items {
		prefix, at := o.code[item[0]:item[1]], item[0]
		if m := keyedBy.FindStringSubmatch(o.text[item[0]:item[1]]); m != nil {
			prefix = m[1] + m[2] + m[3]
			at, _ = o.trim(item[0]+len(m[0]), item[1])
		} else if !nameAlone.MatchString(prefix) {
			o.unsure = append(o.unsure, "*")
			continue
		}
		value := o.code[at:item[1]]
		switch m := required1.FindStringSubmatch(o.text[at:item[1]]); {
		case nameAlone.MatchString(value):
			o.bare[value]++
			o.regs = append(o.regs, [2]string{prefix, value})
		case m != nil && m[1] == packageOf(prefix):
		case isTypedPrefix(prefix) && typedPlugin.MatchString(value) && o.from[word.FindString(value)] == "typescript-eslint":
		default:
			o.unsure = append(o.unsure, prefix)
		}
	}
}

var typedPlugin = regexp.MustCompile(`^[A-Za-z_$][\w$]*\s*\.\s*plugin$`)

// isTypedPrefix says whether a prefix is typescript-eslint's. The name is compared without its "@": written as one
// literal it lay in the built module beside other strings of its length, and together they read as an email address.
func isTypedPrefix(prefix string) bool {
	name, scoped := strings.CutPrefix(prefix, "@")
	return scoped && name == "typescript-eslint"
}

// packageOf is the package ESLint's naming gives a plugin of this prefix.
func packageOf(prefix string) string {
	scope, name, scoped := strings.Cut(prefix, "/")
	switch {
	case scoped:
		return scope + "/eslint-plugin-" + name
	case strings.HasPrefix(prefix, "@"):
		return prefix + "/eslint-plugin"
	}
	return "eslint-plugin-" + prefix
}

// unsurePrefixes is each prefix whose rules may not be the ones of the package of that name. A plugin is that package's
// where it is imported from it and named nowhere but where it is registered.
func (o *outside) unsurePrefixes() []string {
	for _, r := range o.regs {
		prefix, name := r[0], r[1]
		if o.from[name] != packageOf(prefix) || o.uses(name) != 1+o.bare[name] {
			o.unsure = append(o.unsure, prefix)
		}
	}
	return o.unsure
}

// uses is how often a name stands in the config's code, a member of another object and a key apart.
func (o *outside) uses(name string) int {
	n := o.mentions(name)
	for _, at := range word.FindAllStringIndex(o.code, -1) {
		before, after := strings.TrimRight(o.code[:at[0]], " \t\r\n"), strings.TrimLeft(o.code[at[1]:], " \t\r\n")
		if o.code[at[0]:at[1]] == name && strings.HasPrefix(after, ":") && (strings.HasSuffix(before, "{") || strings.HasSuffix(before, ",")) {
			n--
		}
	}
	return n
}

// setsUsedOtherwise names @eslint/js where the file uses it beyond taking a set whole or registering it: what else is
// done with it may change the set.
func (o *outside) setsUsedOtherwise() {
	uses := 0
	for name, from := range o.from {
		if from == "@eslint/js" {
			uses += o.uses(name) - 1 - o.bare[name]
		}
	}
	if uses > o.sets && len(o.found) == 0 {
		o.found = append(o.found, "a set of @eslint/js that is changed or used otherwise")
	}
}

// typedParser says whether the text at these places is typescript-eslint's parser.
func (o *outside) typedParser(from, to int) bool {
	head := word.FindString(o.code[from:to])
	return parserOf.MatchString(o.code[from:to]) && o.from[head] == "typescript-eslint"
}

// astroOptions says whether the parserOptions are those astro-eslint-parser reads an .astro file by, with
// typescript-eslint's parser for its script.
func (o *outside) astroOptions(from, to int) bool {
	m := astroRead.FindStringSubmatch(o.text[from:to])
	return m != nil && o.from[m[1]] == "typescript-eslint"
}

var astroRead = regexp.MustCompile(`^\{\s*parser\s*:\s*([A-Za-z_$][\w$]*)\s*\.\s*parser\s*(?:,\s*(?:extraFileExtensions\s*:\s*\[\s*["']\.astro["']\s*,?\s*\]|sourceType\s*:\s*["']module["']))*\s*,?\s*\}$`)
