package main

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A config's files and ignores give some folders other rules than the root's, and ESLint prints only what applies to
// the file it is given. A config read therefore prints the config of a probe in each folder they name too, and a rule on
// at the root and not on there says so in its entry.
const (
	// notFor is the member a rule's options carry those folders under. No option of a rule has a dot in its name.
	notFor = "scope.notFor"
	// notLookedAtKey is the entry a read holds where a pattern names a folder behind a wildcard. No preset writes it.
	notLookedAtKey = "scope.notLookedAt"
	// stepsInARound and rounds are what a plan holds.
	stepsInARound = 16
	rounds        = 3
)

// madeFolders are the folders of made files: one that the config ignores as a whole is no difference.
var madeFolders = strings.Fields(`node_modules dist build out coverage .next .nuxt .output .svelte-kit .turbo .cache .vercel storybook-static`)

var (
	// scopeAt is where a list of patterns opens: the value of files or ignores, or the argument of globalIgnores.
	scopeAt = regexp.MustCompile(`(?:\b(?:files|ignores)["']?\s*:|\bglobalIgnores\s*\()\s*`)
	// quoted is one text, its content in the group of its quote.
	quoted = regexp.MustCompile(`"((?:[^"\\\n]|\\.)*)"|'((?:[^'\\\n]|\\.)*)'|` + "`([^`\\\\$]*)`")
	// folderName is a folder a probe is placed in.
	folderName = regexp.MustCompile(`^[A-Za-z0-9_.@ /-]+/$`)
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
					i++
				}
			}
		}
	}
	return ""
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

// patterns is every text the config names under files, ignores and globalIgnores. One that is built or imported is not
// among them.
func patterns(config []wire.Config) []string {
	var out []string
	for _, f := range config {
		if f.Data == nil {
			continue
		}
		text := f.Data.Text()
		for _, at := range scopeAt.FindAllStringIndex(text, -1) {
			for _, m := range quoted.FindAllStringSubmatch(listed(text[at[1]:]), -1) {
				out = append(out, m[1]+m[2]+m[3])
			}
		}
	}
	return out
}

// notFollowed says whether a pattern names a folder behind a wildcard, which no probe is placed in: of the parts from
// the first with a glob sign to the one before the last, one that is not * or **. A leading **/ is passed over, and a
// folder of made files is no matter.
func notFollowed(pattern string) bool {
	p := strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(pattern, "!"), "./"), "/")
	for strings.HasPrefix(p, "**/") {
		p = p[3:]
	}
	parts := strings.Split(strings.TrimSuffix(p, "/"), "/")
	first := slices.IndexFunc(parts, func(s string) bool { return strings.ContainsAny(s, "*?[{(!") })
	if first < 0 || slices.ContainsFunc(parts, func(s string) bool { return slices.Contains(madeFolders, s) }) {
		return false
	}
	// What is last is a file's pattern, or **.
	return slices.ContainsFunc(parts[first:max(first, len(parts)-1)], func(s string) bool { return s != "*" && s != "**" })
}

// withNotLookedAt adds the entry that names the patterns the read does not follow, where the config has one.
func withNotLookedAt(config []wire.Config, resp wire.EntriesResponse) (wire.EntriesResponse, error) {
	named := slices.DeleteFunc(patterns(config), func(p string) bool { return !notFollowed(p) })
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
// not seen.
func folders(config []wire.Config) []string {
	var out []string
	for _, p := range patterns(config) {
		if dir := folder(p); dir != "" {
			out = append(out, dir)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// probed is the files a config read of this config prints the config for, in the order of its prints.
func probed(config []wire.Config) []string {
	out := rootProbes(config)
	for _, dir := range folders(config) {
		for _, probe := range probes {
			out = append(out, dir+probe)
		}
	}
	return out
}

// refuseTooManyFolders refuses a config that names more folders than a plan's rounds hold.
func refuseTooManyFolders(config []wire.Config) error {
	most := (stepsInARound*rounds - len(rootProbes(config))) / len(probes)
	if n := len(folders(config)); n > most {
		return plugin.Refusedf("/config/0/data/text", "the config names %d folders under files and ignores, and a read takes %d at most", n, most)
	}
	return nil
}

// onIn is how strong each rule that is on is in the print at index at of have, or none for the word undefined; said is
// false there.
func (e Eslint) onIn(req wire.EntriesRequest, at int) (on map[string]int, said bool, err error) {
	on = map[string]int{}
	if r := req.Have[at]; r.Exit != nil && *r.Exit == 0 && r.Stdout != nil && strings.TrimSpace(string(r.Stdout.Raw())) == "undefined" {
		return on, false, nil
	}
	req.Have = req.Have[:at+1]
	resp, err := e.printed(req)
	if err != nil {
		return nil, false, err
	}
	for _, entry := range resp.Entries {
		if entry.On {
			on[entry.Key] = int(strength(entry))
		}
	}
	return on, true, nil
}

// withScope adds to each rule that is on the folders where one of the probes has it not on, or weaker than the root's
// print of that probe's kind has it. runs are the indexes in have of the prints, in the order of probed.
func (e Eslint) withScope(req wire.EntriesRequest, runs []int, resp wire.EntriesResponse) (wire.EntriesResponse, error) {
	dirs := folders(req.Config)
	if len(dirs) == 0 {
		return resp, nil
	}
	lost := map[string][]string{}
	for kind := range probes {
		root, said, err := e.onIn(req, runs[kind])
		if err != nil {
			return resp, err
		}
		if !said {
			continue
		}
		for n, dir := range dirs {
			on, said, err := e.onIn(req, runs[len(rootProbes(req.Config))+len(probes)*n+kind])
			if err != nil {
				return resp, err
			}
			made := slices.ContainsFunc(strings.Split(dir, "/"), func(s string) bool { return slices.Contains(madeFolders, s) })
			if !said && made {
				continue
			}
			for key := range root {
				typed, err := needsTypes(key)
				if err != nil {
					return resp, err
				}
				// A typed rule, or one of TypeScript alone, is read from the TypeScript print alone.
				if probes[kind] == "probe.js" && (typed || typeScriptAlone(key)) {
					continue
				}
				if on[key] < root[key] && !slices.Contains(lost[key], dir) {
					lost[key] = append(lost[key], dir)
				}
			}
		}
	}
	for n, entry := range resp.Entries {
		if !entry.On || len(lost[entry.Key]) == 0 {
			continue
		}
		slices.Sort(lost[entry.Key])
		options := map[string]json.RawMessage{}
		if len(entry.Options) > 0 {
			if err := json.Unmarshal(entry.Options, &options); err != nil {
				return resp, plugin.Unreadablef("/have", "the options of %s are not an object: %v", entry.Key, err)
			}
		}
		said, err := marshal(lost[entry.Key])
		if err != nil {
			return resp, err
		}
		options[notFor] = said
		b, err := marshal(options)
		if err != nil {
			return resp, err
		}
		resp.Entries[n].Options = wire.Value(b)
	}
	return resp, nil
}
