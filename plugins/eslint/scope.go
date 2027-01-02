package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A config's files and ignores give some folders other rules than the root's, and ESLint prints only what applies to
// the file it is given. A config read therefore prints the config of a probe in each folder they name too, and a rule on
// at the root and not on there says so in its entry.
const (
	// notFor is the member a rule's options carry those folders under. No option of a rule has a dot in its name.
	notFor = "scope.notFor"
	// onlyFor is the member of a rule that is on in some folders and not at the root.
	onlyFor = "scope.onlyFor"
	// keptOptions is the member that holds them where they are no object: a text or a list.
	keptOptions = "scope.options"
	// notLookedAtKey is the entry a read holds where the config names what no probe answers. No preset writes it.
	notLookedAtKey = "scope.notLookedAt"
	// stepsInARound and rounds are what a plan holds.
	stepsInARound = 16
	rounds        = 3
)

// madeFolders are the folders of made files, and .git, which ESLint ignores by itself as it does node_modules: one
// that the config ignores as a whole is no difference.
var madeFolders = strings.Fields(`.git node_modules dist build out coverage .next .nuxt .output .svelte-kit .turbo .cache .vercel storybook-static`)

var (
	// scopeAt is where a list of patterns opens: the value of files or ignores, or the argument of globalIgnores.
	scopeAt = regexp.MustCompile(`(?:\b(?:files|ignores)["']?\s*:|\bglobalIgnores\s*\()\s*`)
	// quoted is one text, its content in the group of its quote.
	quoted = regexp.MustCompile(`"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)'|` + "`([^`\\\\$]*)`")
	// folderName is a folder a probe is placed in.
	folderName = regexp.MustCompile(`^[A-Za-z0-9_.@ /-]+/$`)
	// followedForm is a pattern a probe answers: plain folders, then nothing, a folder, ** or *, or * with an extension,
	// whose lists are in the groups.
	followedForm = regexp.MustCompile(`^(?:[A-Za-z0-9_.@ -]+/)*(?:\.?[A-Za-z0-9_@ -]+|(?:\*\*/)?(?:\*\*|\*|\*\.(?:js|ts|\{([a-z,]+)\}|@\(([a-z|]+)\))))?$`)
	// storyPattern and mainPattern are what storybook's probes answer, where a config names storybook.
	storyPattern = regexp.MustCompile(`^(?:[A-Za-z0-9_.@ -]+/)*(?:\*\*/)?\*\.stor(?:y|ies)\.(?:js|ts|\{[a-z,]+\}|@\([a-z|]+\))$`)
	mainPattern  = regexp.MustCompile(`^\.storybook/main\.(?:js|@\([a-z|]+\))$`)
	// shorthand is files or ignores given by a variable of that name, and basePath is the key, written or given so.
	shorthand = regexp.MustCompile(`[{,]\s*(files|ignores)\s*[,}]`)
	basePath  = regexp.MustCompile(`\bbasePath["']?\s*[:,}]`)
)

// listed is the text of the value that opens text: a list up to its closing bracket, or one quoted text.
func listed(text string) string {
	if m := quoted.FindStringIndex(text); !strings.HasPrefix(text, "[") {
		if m == nil || m[0] != 0 {
			return ""
		}
		return text[:m[1]]
	}
	depth := 0
	for i := 0; i < len(text); i++ {
		switch c := text[i]; c {
		case '[':
			depth++
		case ']':
			if depth--; depth == 0 {
				return text[:i+1]
			}
		case '"', '\'', '`':
			for i++; i < len(text) && text[i] != c && text[i] != '\n'; i++ {
				if text[i] == '\\' {
					if strings.HasPrefix(text[i+1:], "\r\n") {
						i++
					}
					i++
				}
			}
		}
	}
	return ""
}

// written is a config's text with its comments blanked, byte for byte, so that no key and no bracket is read out of one
// or hidden by one. Each blank of its code is spaces too, CR and LF apart, so a pattern's "\s" reads what JavaScript
// reads as blank.
func written(f wire.Config) string { return writtenText(f.Data.Text()) }

var writtenText = remembered(func(text string) string {
	return overParts(text, func(s string) string {
		if comment(s) {
			return strings.Repeat(" ", len(s))
		}
		return s
	}, spaced)
})

// spaced is code with each blank but CR and LF written as spaces, as many as it has bytes.
func spaced(code string) string {
	var b strings.Builder
	for i := 0; i < len(code); {
		r, n := utf8.DecodeRuneInString(code[i:])
		if isBlank(r) && r != '\n' && r != '\r' {
			b.WriteString(strings.Repeat(" ", n))
		} else {
			b.WriteString(code[i : i+n])
		}
		i += n
	}
	return b.String()
}

// folder is the folder a pattern names: its text before the first glob sign, or "" for the root and for one that names
// none. A leading **/ is passed over.
func folder(pattern string) string {
	p := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(pattern, "!"), "./"), "/")
	for strings.HasPrefix(p, "**/") {
		p = p[3:]
	}
	if i := strings.IndexAny(p, "*?[{(!"); i >= 0 {
		p = p[:strings.LastIndex(p[:i], "/")+1]
	} else if p != "" && !strings.HasSuffix(p, "/") {
		if last := p[strings.LastIndex(p, "/")+1:]; strings.Contains(strings.TrimPrefix(last, "."), ".") {
			p = p[:len(p)-len(last)]
		} else {
			p += "/"
		}
	}
	if !folderName.MatchString(p) || strings.Contains("/"+p, "/../") || strings.Contains(p, "//") {
		return ""
	}
	return p
}

// scanned is one config file as written has it, with where scopeAt finds its keys.
type scanned struct {
	path string
	text string
	at   [][]int
}

// scan reads each file of the config that has a text.
func scan(config []wire.Config) []scanned {
	var out []scanned
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := written(f)
		out = append(out, scanned{path: f.Path, text: text, at: scopeAt.FindAllStringIndex(text, -1)})
	}
	return out
}

// patterns is every text the config names under files, ignores and globalIgnores. One that is built or imported is not
// among them.
func patterns(config []wire.Config) []string {
	return patternsOf(scan(config))
}

// patternsOf is patterns of files already scanned.
func patternsOf(files []scanned) []string {
	var out []string
	for _, f := range files {
		for _, at := range f.at {
			for _, m := range quoted.FindAllStringSubmatch(listed(f.text[at[1]:]), -1) {
				out = append(out, m[1]+m[2]+m[3])
			}
		}
	}
	return out
}

// followed says whether a read looks at all a pattern names: its folders are written plainly, and what follows them
// matches a probe of its kind. Every other form is named, so one nobody thought of is named by itself. A leading **/ is
// passed over, and where a pattern only ignores, a folder of made files is no matter.
func followed(pattern string, ignored bool) bool {
	p := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(pattern, "!"), "./"), "/")
	for strings.HasPrefix(p, "**/") {
		p = p[3:]
	}
	// what takes a folder below node_modules back in is looked at by no print
	if strings.HasPrefix(pattern, "!") && inNodeModules(p) {
		return false
	}
	if ignored && slices.ContainsFunc(strings.Split(p, "/"), func(s string) bool { return slices.Contains(madeFolders, s) }) {
		return true
	}
	if strings.Contains("/"+p, "/../") || strings.Contains("/"+p, "/./") {
		return false
	}
	m := followedForm.FindStringSubmatch(p)
	if m == nil {
		return false
	}
	// A list of extensions holds one a probe has.
	list := m[1] + m[2]
	return list == "" || slices.ContainsFunc(strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == '|' }),
		func(s string) bool { return s == "js" || s == "ts" })
}

// underFiles is the patterns a files key names.
func underFiles(config []scanned) map[string]bool {
	out := map[string]bool{}
	for _, f := range config {
		text := f.text
		for _, at := range f.at {
			if !strings.HasPrefix(text[at[0]:], "files") {
				continue
			}
			for _, m := range quoted.FindAllStringSubmatch(listed(text[at[1]:]), -1) {
				out[m[1]+m[2]+m[3]] = true
			}
		}
	}
	return out
}

// htmlComment opens a comment to the line's end in a CommonJS file and none in a module. "-->" does at a line's start
// alone, which a comment's blanked lines do not show, so it is named wherever it stands in code.
var htmlComment = regexp.MustCompile(`<!--|-->`)

// htmlComments names each of them that stands in a config's code: which kind of file it is in is not guessed.
func htmlComments(text string) []string {
	return htmlComment.FindAllString(overLexemes(text, func(s string) string { return strings.Repeat(" ", len(s)) }), -1)
}

// unseen is what the config names a folder or a file by that no probe answers: a pattern that is not followed, files or
// ignores that are built or imported, and a basePath, which moves the folder both are read from.
func unseen(config []wire.Config) []string {
	stories := len(rootProbes(config)) > len(probes)
	texts := scan(config)
	passes := presetPasses(texts, stories)
	files := underFiles(texts)
	out := slices.DeleteFunc(patternsOf(texts), func(p string) bool {
		if ofPreset(p, stories) {
			return passes[p]
		}
		return followed(p, !files[p])
	})
	for _, f := range texts {
		text := f.text
		own := text
		if f.path == builtRead {
			own = strings.ReplaceAll(text, writtenMember, "")
		}
		if basePath.MatchString(own) {
			out = append(out, "basePath")
		}
		out = append(out, unfollowedKeys(text)...)
		out = append(out, htmlComments(text)...)
		for _, at := range f.at {
			name := "ignores"
			if strings.HasPrefix(text[at[0]:], "files") {
				name = "files"
			}
			value := text[at[1]:]
			list := listed(value)
			// A list or a text is taken whole only where nothing but a comma or a closing bracket follows it.
			after := strings.TrimLeft(value[len(list):], " \t\r\n")
			whole := after == "" || strings.ContainsRune(",})]", rune(after[0]))
			if list != "" && whole && strings.Trim(overLexemes(list, unbuilt), "[], \t\r\n") == "" {
				continue
			}
			if list != "" && !whole {
				rest := value[len(list):]
				if i := strings.IndexAny(rest, ",}\n"); i >= 0 {
					rest = rest[:i]
				}
				list += rest
			} else if !strings.HasPrefix(value, "[") || list == "" {
				list = value[:len(value)-len(strings.TrimLeftFunc(value, func(r rune) bool { return !strings.ContainsRune(",})\n", r) }))]
			}
			out = append(out, name+": "+strings.TrimSpace(list))
		}
		for _, m := range shorthand.FindAllStringSubmatch(masked(text), -1) {
			out = append(out, m[1]+": "+m[1])
		}
	}
	return out
}

// unfollowedKeys names each key that is computed or written with an escape, so that the read cannot tell which key it
// is, of an object that also holds rules, plugins or languageOptions. Text is a config's text with its comments blanked.
func unfollowedKeys(text string) []string {
	code := masked(text)
	var out []string
	for from := range len(code) {
		end := -1
		if code[from] == '{' {
			end = closing(code, from)
		}
		if end < 0 {
			continue
		}
		var unfollowed []string
		holds, depth, start := false, 0, from+1
		for i := from + 1; i <= end; i++ {
			c := code[i]
			switch {
			case i < end && strings.IndexByte("{[(", c) >= 0:
				depth++
			case i < end && strings.IndexByte("}])", c) >= 0:
				depth--
			case depth == 0 && (i == end || c == ',' || c == ':'):
				// start is -1 from a key's colon to the next comma: what stands there is a value.
				if start >= 0 {
					key := strings.TrimSpace(text[start:i])
					switch strings.Trim(key, "[]\"'`") {
					case "rules", "plugins", "languageOptions":
						holds = true
					}
					if c == ':' && (strings.HasPrefix(key, "[") || strings.Contains(key, `\`)) {
						unfollowed = append(unfollowed, "key: "+key)
					}
				}
				start = -1
				if c == ',' {
					start = i + 1
				}
			}
		}
		if holds {
			out = append(out, unfollowed...)
		}
	}
	return out
}

// carried is a "\" before a line's end, which carries a text over it.
var carried = regexp.MustCompile(`\\[` + lineEnds + `]`)

// unbuilt takes a comment and a text that is written out out of a list, and leaves what is built: a template text with
// a "$" or an escape, a text carried over a line's end, and a regular expression.
func unbuilt(s string) string {
	if comment(s) || (s[0] == '"' || s[0] == '\'') && !carried.MatchString(s) || s[0] == '`' && !strings.ContainsAny(s, "$\\") {
		return ""
	}
	return s
}

// withNotLookedAt adds the entry that names the patterns the read does not follow, where the config has one. whole is
// what unseen says of the config.
func withNotLookedAt(whole []string, resp wire.EntriesResponse, left ...string) (wire.EntriesResponse, error) {
	named := append(slices.Clone(whole), left...)
	if len(named) == 0 {
		return resp, nil
	}
	slices.Sort(named)
	list, err := marshal(slices.Compact(named))
	if err != nil {
		return resp, err
	}
	options, err := marshal(map[string]json.RawMessage{"patterns": list})
	if err != nil {
		return resp, err
	}
	resp.Entries = append(resp.Entries, wire.Entry{Key: notLookedAtKey, On: true, Severity: wire.SeverityError, Options: wire.Value(options)})
	slices.SortFunc(resp.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	return resp, nil
}

// folders is the folders the config's text names under files and ignores, sorted. A pattern that is built or imported is
// not seen. The patterns of the plugin's own ignore name none there.
func folders(config []wire.Config) []string {
	return slices.Clone(foldersOf.of(config))
}

var foldersOf = &perConfig[[]string]{f: namedFolders}

func namedFolders(config []wire.Config) []string {
	var out []string
	for _, p := range patterns(config) {
		if dir := folder(p); dir != "" && !inNodeModules(dir) && !slices.Contains(ownIgnored, p) {
			out = append(out, dir)
		}
	}
	for _, p := range ownNamedElsewhere(config) {
		out = append(out, folder(p))
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// inNodeModules says whether a folder or a pattern is node_modules or lies below one. ESLint ignores it by itself, so
// no print is asked for there.
func inNodeModules(p string) bool {
	return slices.Contains(strings.Split(p, "/"), "node_modules")
}

// ownIgnored is what build's own ignore names.
var ownIgnored = []string{placedFiles, vendorFiles, venvFiles}

// ownNamedElsewhere is each of ownIgnored that stands anywhere but under the ignores key of an object with no files
// key, which is where build writes it.
func ownNamedElsewhere(config []wire.Config) []string {
	var out []string
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := written(f)
		code := masked(text)
		filed := map[int]bool{} // where each object with a files key opens
		for _, at := range scopeAt.FindAllStringIndex(text, -1) {
			if from, _, ok := enclosing(code, at[0]); ok && strings.HasPrefix(text[at[0]:], "files") {
				filed[from] = true
			}
		}
		for _, m := range shorthand.FindAllStringSubmatchIndex(code, -1) {
			if from, _, ok := enclosing(code, m[2]); ok && code[m[2]:m[3]] == "files" {
				filed[from] = true
			}
		}
		for _, at := range scopeAt.FindAllStringIndex(text, -1) {
			from, _, ok := enclosing(code, at[0])
			own := ok && !filed[from] && strings.HasPrefix(text[at[0]:], "ignores")
			for _, m := range quoted.FindAllStringSubmatch(listed(text[at[1]:]), -1) {
				if p := m[1] + m[2] + m[3]; !own && slices.Contains(ownIgnored, p) {
					out = append(out, p)
				}
			}
		}
	}
	return out
}

// probed is the files a config read of this config prints the config for, in the order of its prints.
func probed(config []wire.Config) []string {
	out := rootProbes(config)
	for _, dir := range probedFolders(config) {
		for _, probe := range probes {
			out = append(out, dir+probe)
		}
	}
	return out
}

// readsAlone is whether the first round of this config's plan is its reads and nothing else. A config that takes in the
// built file alone and whose own prints need more than one round prints in the first round too, so that a whole round is
// always left for the folders the built file alone names.
func readsAlone(config []wire.Config) bool {
	return len(probed(config)) <= stepsInARound || slices.ContainsFunc(config, func(f wire.Config) bool {
		if f.Data == nil {
			return false
		}
		found, err := imported("", f.Data.Text())
		return err == nil && len(found) > 0
	})
}

// printsHeld is how many prints the rounds of a plan hold for a config with these sources. The folders its files name
// are known after the first round, so no more of them follow than the later rounds hold.
func printsHeld(config []wire.Config, in sources) int {
	if len(in.asks) == 0 {
		return stepsInARound * rounds
	}
	held := 0
	if !readsAlone(config) {
		held = stepsInARound - in.first
	}
	// a round that asks for files prints nothing, the first and the last apart, so each link of a chain of imports past
	// the first takes a round from the prints
	switch len(in.levels) {
	case 1:
		return held + stepsInARound*(rounds-1)
	case 2:
		return held + stepsInARound
	}
	return held + stepsInARound - in.levels[len(in.levels)-1]
}

// refuseTooManyFolders refuses a config that names more folders than a plan's rounds hold.
func refuseTooManyFolders(config []wire.Config) error {
	room := stepsInARound*rounds - len(rootProbes(config))
	if takesBuilt(config) {
		room-- // the read of the built file
	}
	most := room / len(probes)
	if n := len(folders(config)); n > most {
		return plugin.Refusedf("/config/0/data/text", "the config names %d folders under files and ignores, and a read takes %d at most", n, most)
	}
	return nil
}

// onIn is each rule that is on in the print at index at of have, or none for the word undefined; said is false there.
func onIn(prints printsRead, at int) (on map[string]wire.Entry, said bool, err error) {
	on = map[string]wire.Entry{}
	if r := prints.req.Have[at]; r.Exit != nil && *r.Exit == 0 && r.Stdout != nil && strings.TrimSpace(string(r.Stdout.Raw())) == "undefined" {
		return on, false, nil
	}
	resp, err := prints.at(at)
	if err != nil {
		return nil, false, err
	}
	for _, entry := range resp.Entries {
		if entry.On {
			on[entry.Key] = entry
		}
	}
	return on, true, nil
}

// otherKind is whether the probe of kind does not tell of the rule: a typed rule, or one of TypeScript alone, is read
// from the TypeScript print alone.
func otherKind(probe, key string) (bool, error) {
	typed, err := readsTyped(key)
	return probe == "probe.js" && (typed || typeScriptAlone(key)), err
}

// mostExcepts is the most exceptions the contract lets an entry hold.
const mostExcepts = 1024

// excepted is the exceptions of a rule that is on for the folders the config ignores as a whole, or one partial one where
// they are more than an entry holds. A folder is matched at any depth, since what a pattern is counted from is not read.
// Its files are those of the endings the built file lints, so that a folder with no such file in it is no finding.
func excepted(dirs []string) []wire.Except {
	if len(dirs) > mostExcepts {
		return []wire.Except{{Partial: true, At: "ignores"}}
	}
	// gragas's globs take no braces, so each ending of flatFiles has a glob of its own
	endings := strings.Split(strings.TrimSuffix(strings.TrimPrefix(flatFiles, "**/*.{"), "}"), ",")
	var out []wire.Except
	for _, dir := range dirs {
		files := make([]string, 0, len(endings))
		for _, ending := range endings {
			files = append(files, "**/"+dir+"**/*."+ending)
		}
		out = append(out, wire.Except{Files: files, On: new(bool)})
	}
	return out
}

// madeDir says whether the config's ignoring the folder as a whole is no difference: a folder of made files, or the
// one gragas places its presets in, which the built file ignores itself.
func madeDir(dir string) bool {
	return dir == folder(placedFiles) || slices.ContainsFunc(strings.Split(dir, "/"), func(s string) bool { return slices.Contains(madeFolders, s) })
}

// ignoredWhole says whether the folder at index n of read's has no config printed for either probe, where the root has one
// for each.
func ignoredWhole(prints printsRead, runs []int, read reading, n int) (bool, error) {
	for kind := range probes {
		_, rootSaid, err := onIn(prints, runs[kind])
		if err != nil {
			return false, err
		}
		_, said, err := onIn(prints, runs[len(read.root)+len(probes)*n+kind])
		if err != nil || !rootSaid || said {
			return false, err
		}
	}
	return true, nil
}

// withScope adds to each rule that is on the folders where one of the probes has it not on, or weaker than the root's
// print of that probe's kind has it. A rule on in such folders alone gets an entry that names them, as the weakest of
// them has it, and names under notFor too each of them where a probe has it not on. A folder the config ignores as a
// whole is named by no rule's options: each rule that is on gets an exception for it. A folder whose print has a rule at
// the root's strength and set otherwise is added to differ. runs are the indexes in have of the prints, the root's and then each folder's of read.
func withScope(prints printsRead, runs []int, read reading, resp wire.EntriesResponse, differ map[string][]string) (wire.EntriesResponse, error) {
	dirs := read.dirs
	if len(dirs) == 0 {
		return resp, nil
	}
	lost, only, inner := map[string][]string{}, map[string][]string{}, map[string]wire.Entry{}
	// part is the folders of only where a probe has the rule not on.
	part := map[string][]string{}
	atRoot := map[string]bool{}
	for _, entry := range resp.Entries {
		atRoot[entry.Key] = entry.On
	}
	// ignored are the folders the config ignores as a whole, a made one left out: that one is not told at all.
	var ignored []string
	for n, dir := range dirs {
		whole, err := ignoredWhole(prints, runs, read, n)
		if err != nil {
			return resp, err
		}
		if whole && !madeDir(dir) {
			ignored = append(ignored, dir)
		}
	}
	for kind := range probes {
		root, said, err := onIn(prints, runs[kind])
		if err != nil {
			return resp, err
		}
		rootSaid := said
		for n, dir := range dirs {
			on, said, err := onIn(prints, runs[len(read.root)+len(probes)*n+kind])
			if err != nil {
				return resp, err
			}
			other := func(key string) (bool, error) { return otherKind(probes[kind], key) }
			for key, entry := range on {
				skip, err := other(key)
				if err != nil {
					return resp, err
				}
				if skip || atRoot[key] {
					continue
				}
				if !slices.Contains(only[key], dir) {
					only[key] = append(only[key], dir)
				}
				if held, ok := inner[key]; !ok || strength(entry) < strength(held) {
					inner[key] = entry
				}
			}
			made := madeDir(dir)
			if !rootSaid || !said && made || slices.Contains(ignored, dir) {
				continue
			}
			for key, at := range root {
				skip, err := other(key)
				if err != nil {
					return resp, err
				}
				if skip {
					continue
				}
				if held, ok := on[key]; (!ok || strength(held) < strength(at)) && !slices.Contains(lost[key], dir) {
					lost[key] = append(lost[key], dir)
				} else if ok && unlike(at, held) && !slices.Contains(differ[key], dir) {
					differ[key] = append(differ[key], dir)
				}
			}
		}
	}
	for n, dir := range dirs {
		made := madeDir(dir)
		for kind := range probes {
			_, rootSaid, err := onIn(prints, runs[kind])
			if err != nil {
				return resp, err
			}
			on, said, err := onIn(prints, runs[len(read.root)+len(probes)*n+kind])
			if err != nil {
				return resp, err
			}
			// A kind the config lints nowhere lacks no rule, nor does a made folder that is ignored.
			if !said && (!rootSaid || made) {
				continue
			}
			for key, dirs := range only {
				if _, ok := on[key]; ok || !slices.Contains(dirs, dir) || slices.Contains(part[key], dir) {
					continue
				}
				skip, err := otherKind(probes[kind], key)
				if err != nil {
					return resp, err
				}
				if !skip {
					part[key] = append(part[key], dir)
				}
			}
		}
	}
	resp.Entries = slices.DeleteFunc(resp.Entries, func(entry wire.Entry) bool { _, ok := inner[entry.Key]; return ok })
	for _, entry := range inner {
		resp.Entries = append(resp.Entries, entry)
	}
	slices.SortFunc(resp.Entries, func(a, b wire.Entry) int { return strings.Compare(a.Key, b.Key) })
	for n, entry := range resp.Entries {
		member, named := notFor, lost[entry.Key]
		if len(only[entry.Key]) > 0 {
			member, named = onlyFor, only[entry.Key]
		}
		if entry.On {
			resp.Entries[n].Except = excepted(ignored)
		}
		if !entry.On || len(named) == 0 {
			continue
		}
		slices.Sort(named)
		unlike := part[entry.Key]
		slices.Sort(unlike)
		options, err := membersOf(entry)
		if err != nil {
			return resp, err
		}
		said, err := marshal(named)
		if err != nil {
			return resp, err
		}
		options[member] = said
		if member == onlyFor && len(unlike) > 0 {
			if options[notFor], err = marshal(unlike); err != nil {
				return resp, err
			}
		}
		b, err := marshal(options)
		if err != nil {
			return resp, err
		}
		resp.Entries[n].Options = wire.Value(b)
	}
	return resp, nil
}
