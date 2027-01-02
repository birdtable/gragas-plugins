package main

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// What tsc takes in: a tsconfig's include, exclude and files say which files are checked at all, and each entry says
// where they leave some out, as exceptions on which no option holds. A file that a taken one imports is checked too,
// which no config says.

// tsconfigs is the glob of the names a config read asks for in the config's folder: a second tsconfig there may take in
// what the config leaves out, and gragas reads tsconfig.json alone.
const tsconfigs = "tsconfig*.json"

// mostBytes is the most bytes of one glob, and of at; mostAll is the most of an exception's globs together, which
// stand on every entry. Past either bound gragas refuses the whole answer.
const (
	mostBytes = 1024
	mostAll   = 64 << 10
)

// mostSteps is the most steps a plan holds.
const mostSteps = 16

// mostGlobs is the most globs the contract lets an exception hold.
const mostGlobs = 1024

var (
	typeScriptEndings  = []string{".ts", ".tsx", ".mts", ".cts"}
	javaScriptEndings  = []string{".js", ".jsx", ".mjs", ".cjs"}
	declarationEndings = []string{".d.ts", ".d.mts", ".d.cts"}
	// installed are the folders of installed packages, which tsc leaves out by itself.
	installed = []string{"node_modules", "bower_components", "jspm_packages"}
)

// nameSteps are the reads of names a config read asks beside the used steps for bases: of the tsconfig files in the
// config's folder, and of its hidden files with a TypeScript ending where a plan has room. None where the folder's name
// is no glob.
func nameSteps(config wire.Config, used int) []wire.Step {
	dir := path.Dir(config.Path)
	if strings.ContainsAny(dir, `*?[]{}\`) {
		return nil
	}
	read := func(glob string) wire.Step {
		return wire.Step{Read: &wire.Read{Glob: path.Join(dir, glob), Names: true}}
	}
	out := []wire.Step{read(tsconfigs)}
	var hidden []wire.Step
	for _, e := range typeScriptEndings {
		hidden = append(hidden, read("**/.*"+e), read("**/.*/**/*"+e))
	}
	if used+len(out)+len(hidden) <= mostSteps {
		out = append(out, hidden...)
	}
	return out
}

// askedHidden says whether the plan of config's first round asked for the names of its hidden files.
func askedHidden(config wire.Config) bool {
	bases, err := closure(config, 0, nil)
	return err == nil && len(nameSteps(config, len(bases))) > 1
}

// chain is a config with the bases of the project that it extends, as a config read has them.
type chain struct {
	native bool              // tsc is the compiler of 7, to which a null stands over a base's key
	found  map[string][]byte // each base read, by its path from the project's root
	bases  []string          // the ones the config extends, by path
}

// keyIn is the value the config at name holds under key, its own or else its bases', a later base before an earlier one,
// and the folder of the file that holds it. A base that is a package is not read.
func (c *chain) keyIn(name string, data []byte, key string, at int) (value json.RawMessage, folder string, ok bool) {
	top, _, err := members(plain(data))
	if err != nil {
		return nil, "", false
	}
	// To tsc 6 a null is as good as no key, and does not stand over a base's; to 7 it unsets the base's.
	if v, said := top[key]; set(v) {
		return v, path.Dir(name), true
	} else if said && c.native {
		return nil, "", false
	}
	if at >= depth {
		return nil, "", false
	}
	extends, err := extendedPaths(refusedAt, name, data, true)
	if err != nil {
		return nil, "", false
	}
	for _, to := range slices.Backward(extends) {
		if to, held := c.base(name, to); held {
			if v, folder, ok := c.keyIn(to, c.found[to], key, at+1); ok {
				return v, folder, true
			}
		}
	}
	return nil, "", false
}

// base is the path of the file read for an extends of to in the config at name.
func (c *chain) base(name, to string) (string, bool) {
	if !strings.HasPrefix(to, ".") {
		return "", false
	}
	target := path.Join(path.Dir(name), strings.ReplaceAll(to, `\`, "/"))
	for _, n := range []string{target, target + ".json"} {
		if _, ok := c.found[n]; ok {
			return n, true
		}
	}
	return "", false
}

// packageBase is the first base from a package that tsc would take key from, where the config at name and the bases
// read do not set it first; held says one of them sets it.
func (c *chain) packageBase(name string, data []byte, key string, at int) (pkg string, held bool) {
	top, _, err := members(plain(data))
	if err != nil {
		return "", false
	}
	if v, said := top[key]; set(v) || said && c.native {
		return "", true
	}
	var one string
	var extends []string
	if json.Unmarshal(top["extends"], &one) == nil {
		extends = []string{one}
	} else {
		_ = json.Unmarshal(top["extends"], &extends)
	}
	for _, to := range slices.Backward(extends) {
		if !strings.HasPrefix(to, ".") {
			return to, false
		}
		if to, ok := c.base(name, to); ok && at < depth {
			if pkg, held := c.packageBase(to, c.found[to], key, at+1); held || pkg != "" {
				return pkg, held
			}
		}
	}
	return "", false
}

// follow adds to bases each file that the config at name extends.
func (c *chain) follow(name string, data []byte, at int) {
	extends, err := extendedPaths(refusedAt, name, data, true)
	if err != nil || at >= depth {
		return
	}
	for _, to := range extends {
		if to, held := c.base(name, to); held {
			c.bases = append(c.bases, to)
			c.follow(to, c.found[to], at+1)
		}
	}
}

// print is what a config read takes from tsc's print.
type print struct {
	Options struct {
		AllowJs        bool   `json:"allowJs"`
		CheckJs        bool   `json:"checkJs"`
		OutDir         string `json:"outDir"`
		DeclarationDir string `json:"declarationDir"`
	} `json:"compilerOptions"`
	Include []string `json:"include"`
	Exclude []string `json:"exclude"`
}

// pattern is one text of include, exclude or files, and the folder it is written from, from the project's root.
type pattern struct{ text, from string }

// takes is what a config says of the files tsc takes in.
type takes struct {
	folder  string // the config's folder, from the project's root, "" for the root
	scratch string
	native  bool // as in chain
}

// resolved is p from the config's folder, "." for the folder itself. outside says it names nothing below that folder,
// above that it starts from above the project's root by a name, which may be the root's own, and unsaid that gragas's
// globs cannot say it.
func (t takes) resolved(p pattern) (rel string, outside, above, unsaid bool) {
	s, from := strings.ReplaceAll(p.text, `\`, "/"), p.from
	if rest, ok := strings.CutPrefix(s, "${configDir}"); ok {
		s, from = "."+rest, t.folder
	}
	if rootedPath(s) {
		rest, ok := strings.CutPrefix(s, t.scratch+"/")
		if !ok {
			return "", false, false, true
		}
		s, from = rest, ""
	}
	full := path.Join(from, s)
	// From above the root, what is left is read from the folder that holds everything read here.
	if full == ".." || strings.HasPrefix(full, "../") {
		for full == ".." || strings.HasPrefix(full, "../") {
			full = strings.TrimPrefix(strings.TrimPrefix(full, ".."), "/")
		}
		first, _, _ := strings.Cut(full, "/")
		switch {
		case full == "":
			return ".", false, false, false
		case strings.ContainsAny(first, "*?"):
			return "", false, false, true
		}
		return "", true, true, false
	}
	if full == "" {
		full = "."
	}
	if t.folder != "" {
		switch {
		case full == t.folder || full == ".":
			full = "."
		case strings.HasPrefix(full, t.folder+"/"):
			full = full[len(t.folder)+1:]
		default:
			// It names the folder from above: by a folder that holds it, or by a wildcard.
			parts, wild := strings.Split(full, "/"), false
			for i, name := range strings.Split(t.folder, "/") {
				if i >= len(parts) {
					break
				}
				if parts[i] == "**" {
					return "", false, false, true
				}
				if ok, err := path.Match(parts[i], name); err != nil || !ok {
					return "", true, false, false
				}
				wild = wild || strings.ContainsAny(parts[i], "*?")
			}
			if wild || len(parts) > len(strings.Split(t.folder, "/")) {
				return "", false, false, true
			}
			full = "."
		}
	}
	for part := range strings.SplitSeq(full, "/") {
		if strings.ContainsAny(part, `[]{}`) || part != "**" && strings.Contains(part, "**") {
			return "", false, false, true
		}
	}
	// An ending written with a wildcard may be any of them.
	if ext := path.Ext(path.Base(full)); ext != ".*" && strings.ContainsAny(ext, "*?") {
		return "", false, false, true
	}
	// A glob that starts with ! is refused: tsc takes the ! for a part of a name.
	if strings.HasPrefix(full, "!") {
		return "", false, false, true
	}
	return full, false, false, false
}

// globsOf are gragas's globs for the files of the endings that rel names: by include, or by exclude, which leaves out too
// all below what it matches.
func globsOf(rel string, exclude bool, endings []string) []string {
	var out []string
	add := func(stem string) {
		for _, e := range endings {
			out = append(out, stem+e)
		}
	}
	all := func(folder string) { add(path.Join(folder, "**/*")) }
	dir, last := path.Split(rel)
	switch {
	case rel == ".":
		all("")
	case last == "**":
		all(dir)
	case !strings.ContainsAny(last, ".*?"):
		all(rel)
	case slices.Contains(typeScriptEndings, path.Ext(last)) || slices.Contains(javaScriptEndings, path.Ext(last)):
		if slices.Contains(endings, path.Ext(last)) {
			out = append(out, rel)
		}
	case strings.HasSuffix(last, ".*"):
		stem := strings.TrimSuffix(rel, ".*")
		add(stem)
		add(stem + ".*") // name.d.ts and its like
	case strings.HasSuffix(last, "*"):
		add(rel)
		if exclude {
			all(rel)
		}
	case exclude:
		all(rel)
	}
	return out
}

// anyHeld says whether one of the globs, of *, ? and ** alone, holds one of the names. Past the bound of an
// exception's globs it says so of none being asked: what is not known is taken to be held.
func anyHeld(globs, names []string) bool {
	if len(globs) > mostGlobs || len(names) > mostGlobs {
		return len(names) > 0
	}
	held := make([]*regexp.Regexp, len(globs))
	for i, glob := range globs {
		re := regexp.QuoteMeta(glob)
		re = strings.ReplaceAll(re, `\*\*/`, `(?:[^/]*/)*`)
		re = strings.ReplaceAll(re, `/\*\*`, `(?:/[^/]*)*`)
		re = strings.ReplaceAll(re, `\*`, `[^/]*`)
		re = strings.ReplaceAll(re, `\?`, `[^/]`)
		held[i] = regexp.MustCompile("^" + re + "$")
	}
	return slices.ContainsFunc(names, func(name string) bool {
		return slices.ContainsFunc(held, func(re *regexp.Regexp) bool { return re.MatchString(name) })
	})
}

// leftBy is one exception's globs, or why they cannot say it.
type leftBy struct {
	globs  []string
	unsaid bool
}

func (s *leftBy) add(t takes, p pattern, exclude bool, endings []string) {
	rel, outside, above, unsaid := t.resolved(p)
	switch {
	case unsaid || above && exclude:
		s.unsaid = true
	case !outside:
		s.globs = append(s.globs, globsOf(rel, exclude, endings)...)
	}
}

// except is the exception of s for the setting: its globs by files or by outside, or a partial one.
func (s leftBy) except(setting string, outside bool, unread string) wire.Except {
	slices.Sort(s.globs)
	s.globs = slices.Compact(s.globs)
	all, long := 0, false
	for _, g := range s.globs {
		all, long = all+len(g), long || len(g) > mostBytes
	}
	switch {
	case unread != "":
		return wire.Except{Partial: true, At: short(setting + unread)}
	case s.unsaid || len(s.globs) > mostGlobs || long || all > mostAll:
		return wire.Except{Partial: true, At: setting}
	case outside:
		return wire.Except{Outside: s.globs, On: new(bool)}
	}
	return wire.Except{Files: s.globs, On: new(bool)}
}

// short is at within its bound, ending at a whole character.
func short(at string) string {
	if len(at) <= mostBytes {
		return at
	}
	n := mostBytes
	for n > 0 && !utf8.RuneStart(at[n]) {
		n--
	}
	return at[:n]
}

// leftOut is the exceptions of every entry of a config read: the files that include, files and exclude leave out.
func leftOut(req wire.EntriesRequest) ([]wire.Except, error) {
	out := []wire.Except{}
	if len(req.Config) == 0 || req.Config[0].Data == nil {
		return out, nil
	}
	config := req.Config[0]
	c := &chain{found: map[string][]byte{}, native: native(req.ToolVersion)}
	var shown print
	var names, hidden []string
	more, moreHidden := 0, 0
	for i, r := range req.Have {
		switch {
		case r.Kind == wire.KindRead:
			for _, f := range r.Files {
				c.found[f.Path] = f.Data.Data
			}
			// A read of hidden files gives paths with a TypeScript ending, and one of tsconfig files none.
			list, count := &names, &more
			if len(r.Paths) > 0 && slices.Contains(typeScriptEndings, path.Ext(r.Paths[0])) {
				list, count = &hidden, &moreHidden
			}
			*list = append(*list, r.Paths...)
			if r.LeftOut != nil {
				*count += r.LeftOut.Paths
			}
		case r.Stdout != nil:
			if err := json.Unmarshal(r.Stdout.Raw(), &shown); err != nil {
				return nil, fmt.Errorf("/have/%d/stdout: the print's include and exclude are not read: %w", i, err)
			}
		}
	}
	data := config.Data.Raw()
	c.follow(config.Path, data, 0)
	t := takes{folder: path.Dir(config.Path), scratch: strings.TrimSuffix(req.Scratch, "/"), native: c.native}
	if t.folder == "." {
		t.folder = ""
	}

	endings := typeScriptEndings
	var others []string // the endings tsc does not take, which no exception is for
	if shown.Options.AllowJs || shown.Options.CheckJs {
		endings = slices.Concat(typeScriptEndings, javaScriptEndings)
	} else {
		others = javaScriptEndings
	}

	listed := func(key string) (list []pattern, held bool) {
		v, folder, ok := c.keyIn(config.Path, data, key, 0)
		if !ok {
			return nil, false
		}
		var texts []string
		if json.Unmarshal(v, &texts) != nil {
			return nil, false
		}
		for _, s := range texts {
			list = append(list, pattern{s, folder})
		}
		return list, true
	}
	printed := func(texts []string) (list []pattern) {
		for _, s := range texts {
			list = append(list, pattern{s, path.Dir(config.Path)})
		}
		return list
	}
	files, hasFiles := listed("files")
	include, hasInclude := listed("include")
	// tsc prints include as it resolved it, but none where it is its default.
	switch {
	case shown.Include != nil:
		include = printed(shown.Include)
	case hasInclude && len(include) > 0 || !hasInclude && !hasFiles:
		include = []pattern{{"**/*", path.Dir(config.Path)}}
	}
	exclude := printed(shown.Exclude)
	if shown.Exclude == nil {
		exclude, _ = listed("exclude")
	}

	// made are the folders that are no difference: installed packages, the compiler's output and gragas's own.
	made := []string{".gragas"}
	for _, dir := range []string{shown.Options.OutDir, shown.Options.DeclarationDir} {
		if dir == "" {
			continue
		}
		if rel, outside, _, unsaid := t.resolved(pattern{dir, path.Dir(config.Path)}); !outside && !unsaid && rel != "." {
			made = append(made, rel)
		}
	}
	isMade := func(rel string) bool {
		return slices.ContainsFunc(strings.Split(rel, "/"), func(s string) bool { return slices.Contains(installed, s) }) ||
			slices.ContainsFunc(made, func(dir string) bool { return rel == dir || strings.HasPrefix(rel, dir+"/") })
	}

	taken := leftBy{}
	for _, p := range include {
		taken.add(t, p, false, endings)
	}
	excluded := leftBy{}
	for _, p := range exclude {
		if rel, outside, _, unsaid := t.resolved(p); len(include) == 0 || !outside && !unsaid && isMade(rel) {
			continue
		}
		excluded.add(t, p, true, endings)
	}
	// A name under files is taken whatever exclude says, which no glob can take back out of an exception.
	var named []string
	for _, p := range files {
		rel, outside, _, unsaid := t.resolved(p)
		switch {
		// To tsc a * or ? in a name under files is a part of the name.
		case unsaid || strings.ContainsAny(p.text, "*?"):
			taken.unsaid = true
		case !outside:
			named = append(named, rel)
		}
	}
	if len(excluded.globs) > 0 && anyHeld(excluded.globs, named) {
		excluded.unsaid = true
	}
	taken.globs = append(taken.globs, named...)

	unread := ""
	if beside := besideTsconfigs(config.Path, c.bases, names, more); beside != "" {
		unread = ", with " + beside + " beside tsconfig.json, which is not read"
	}
	// Beside an include a base's files only add to what is checked. With none they would take the default's place.
	if pkg, _ := c.packageBase(config.Path, data, "files", 0); pkg != "" && shown.Include == nil && !hasInclude {
		unread += ", with the files of the base " + pkg + ", which are not read"
	}
	everything := globsOf(".", false, endings)
	whole := !taken.unsaid && !slices.ContainsFunc(everything, func(g string) bool { return !slices.Contains(taken.globs, g) })
	setting := "include"
	if hasFiles {
		setting = "include and files"
	}
	switch {
	case whole:
	case len(include) == 0 && hasFiles:
		// What the named files import is checked too, so which files are left out is not known.
		taken.unsaid = true
		out = append(out, taken.except("files", true, unread))
	default:
		if len(taken.globs) == 0 && !taken.unsaid {
			out = append(out, leftBy{globs: everything}.except(setting, false, unread))
			break
		}
		for _, e := range others {
			taken.globs = append(taken.globs, "**/*"+e)
		}
		for _, name := range installed[:1] {
			taken.globs = append(taken.globs, "**/"+name+"/**")
		}
		taken.globs = append(taken.globs, ".gragas/**")
		// The compiler writes JavaScript and declarations below its output folders, and no other TypeScript.
		for _, dir := range made[1:] {
			for _, e := range slices.Concat(declarationEndings, javaScriptEndings) {
				taken.globs = append(taken.globs, dir+"/**/*"+e)
			}
		}
		out = append(out, taken.except(setting, true, unread))
	}
	if len(excluded.globs) > 0 || excluded.unsaid {
		out = append(out, excluded.except("exclude", false, unread))
	}
	// With files alone nothing is taken by a wildcard, and the answer is partial already.
	if len(include) == 0 && hasFiles {
		return out, nil
	}
	skipped := t.hidden(hidden, include, named, isMade)
	if len(skipped.globs) > 0 || skipped.unsaid && len(hidden) > 0 || moreHidden > 0 || !askedHidden(config) {
		skipped.unsaid = skipped.unsaid || moreHidden > 0 || !askedHidden(config)
		out = append(out, skipped.except(setting, false, unread))
	}
	return out, nil
}

// hidden is the files of paths, each with a hidden name in it, that tsc's wildcards skip: those no include names by
// its dot and files does not name.
func (t takes) hidden(paths []string, include []pattern, named []string, isMade func(string) bool) leftBy {
	out := leftBy{}
	var wanted [][]string
	for _, p := range include {
		rel, outside, _, unsaid := t.resolved(p)
		switch {
		case unsaid || len(wanted) == mostGlobs:
			out.unsaid = true
			continue
		case outside:
			continue
		}
		parts := strings.Split(rel, "/")
		// A folder named alone means all below it.
		switch last := parts[len(parts)-1]; {
		case rel == ".":
			parts = []string{"**", "*"}
		case last == "**" || !strings.ContainsAny(last, ".*?"):
			parts = append(parts, "**", "*")
		}
		wanted = append(wanted, parts)
	}
	for _, p := range paths {
		rel := p
		if t.folder != "" {
			rel = strings.TrimPrefix(p, t.folder+"/")
		}
		parts := strings.Split(rel, "/")
		if !slices.ContainsFunc(parts, dotted) || isMade(rel) || slices.Contains(named, rel) ||
			slices.ContainsFunc(wanted, func(w []string) bool { return takesPath(w, parts, t.native) }) {
			continue
		}
		out.unsaid = out.unsaid || strings.ContainsAny(rel, `*?[]{}\`) || strings.HasPrefix(rel, "!")
		out.globs = append(out.globs, rel)
	}
	return out
}

func dotted(name string) bool { return strings.HasPrefix(name, ".") }

// takesPath says whether tsc's include of these parts takes the path of these names: a wildcard takes a hidden name
// where its part begins with a dot, and to 6 also where the part is a * with the whole name matching what follows, as
// in *.*.
// Each part is held to each name once, however many ** stand in it.
func takesPath(parts, names []string, native bool) bool {
	// reached[i] says the parts so far take the first i names.
	reached := make([]bool, len(names)+1)
	reached[0] = true
	for _, part := range parts {
		next := make([]bool, len(names)+1)
		for i := range next {
			switch {
			case part == "**":
				next[i] = reached[i] || i > 0 && next[i-1] && !dotted(names[i-1])
			case i > 0:
				next[i] = reached[i-1] && takesName(part, names[i-1], native)
			}
		}
		reached = next
	}
	return reached[len(names)]
}

func takesName(part, name string, native bool) bool {
	if dotted(name) && !dotted(part) {
		rest, star := strings.CutPrefix(part, "*")
		if !star || native {
			return false
		}
		part = rest
	}
	ok, err := path.Match(part, name)
	return err == nil && ok
}

// mostNamed is how many of the tsconfig files beside the config an exception names.
const mostNamed = 3

// besideTsconfigs names the tsconfig files of the config's folder that are neither the config nor a base of it, "" for
// none.
func besideTsconfigs(config string, bases, names []string, more int) string {
	other := slices.DeleteFunc(slices.Clone(names), func(n string) bool { return n == config || slices.Contains(bases, n) })
	slices.Sort(other)
	for i, n := range other {
		other[i] = path.Base(n)
	}
	switch {
	case len(other) == 0 && more == 0:
		return ""
	case len(other) > mostNamed:
		more += len(other) - mostNamed
		other = other[:mostNamed]
	}
	out := strings.Join(other, ", ")
	if more > 0 {
		out = strings.TrimPrefix(out+fmt.Sprintf(" and %d more tsconfig files", more), " and ")
	}
	return out
}
