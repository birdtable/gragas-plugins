package main

import (
	"encoding/json"
	"errors"
	"path"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// Compare holds the project's .gitleaks.toml, and the file it extends, against the entries. gitleaks prints no config
// in effect, so the files are what is read. A default rule switched off is looser than the built file, which reads
// every default rule but those the entries say off.

// ask is what the entries of every package ask: the rule ids on and off, with their rules, and the rules and folders
// of the scan as a whole.
type ask struct {
	on, off map[string][]string
	rules   []string
	folders []string
}

func asked(packages []wire.BuildPackage) ask {
	a := ask{on: map[string][]string{}, off: map[string][]string{}}
	whole := false
	for _, pkg := range packages {
		for _, e := range pkg.Entries {
			if e.Off {
				a.off[e.Key] = union(a.off[e.Key], e.Rules)
				continue
			}
			a.on[e.Key] = union(a.on[e.Key], e.Rules)
			a.rules = union(a.rules, e.Rules)
			a.folders = union(a.folders, []string{pkg.Folder})
			whole = whole || pkg.Folder == ""
		}
	}
	// The root takes in every folder.
	if whole {
		a.folders = []string{}
	}
	return a
}

// Compare says how the project's files stand against the entries.
func (Gitleaks) Compare(req wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	a := asked(req.Packages)
	built := builtOff(req.Built)
	defaults := defaultRules()
	for _, id := range sortedIDs(a.on) {
		// A rule of the project's own is not what the built file gives.
		if built == nil || built[id] || !slices.Contains(defaults, id) {
			for _, rule := range a.on[id] {
				out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: a.folders})
			}
		}
	}

	read := map[string]bool{}
	var visit func(i int, deeper bool)
	visit = func(i int, deeper bool) {
		f := req.Own[i]
		read[f.Path] = true
		text := f.Data.Text()
		s, err := parse(text, "/own")
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: why(err)})
			return
		}
		switch {
		case s.extendPath != "" && !isBuilt(s.extendPath):
			p, err := resolveExtend(s.extendPath, "/own")
			j := -1
			if err == nil {
				j = slices.IndexFunc(req.Own, func(f wire.File) bool { return f.Path == p })
			}
			switch {
			case j < 0 || !deeper:
				out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "it extends " + s.extendPath + ", which is not read"})
			case !read[p]:
				visit(j, false)
			}
		case s.extendPath == "" && !s.useDefault:
			compareAll(&out, a, f.Path, find(text, "[extend]"))
		}
		out.Lines = append(out.Lines, disabledLines(a, f.Path, s, find(text, "disabledrules"))...)
		tables := ruleTables(text)
		for i, r := range s.rules {
			at := [2]int{}
			if i < len(tables) {
				at = tables[i]
			}
			theirs, err := json.Marshal(r.id)
			if err != nil {
				continue
			}
			out.Lines = append(out.Lines, wire.CompareLine{File: f.Path, Line: at[0], EndLine: at[1], Folders: []string{},
				Verdict: wire.VerdictExtra, Theirs: theirs})
		}
	}
	if i := slices.IndexFunc(req.Own, func(f wire.File) bool { return f.Path == defaultName }); i >= 0 {
		visit(i, true)
	}
	for _, f := range req.Own {
		if !read[f.Path] {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "gitleaks does not read it through " + defaultName})
		}
	}
	return out, nil
}

// compareAll says that a config leaves the default rules out, for each rule of the scan.
func compareAll(out *wire.CompareResponse, a ask, file string, at [2]int) {
	for _, rule := range a.rules {
		looser := true
		out.Lines = append(out.Lines, wire.CompareLine{File: file, Line: at[0], EndLine: at[1], Rule: rule, Folders: a.folders,
			Verdict: wire.VerdictWeaker, Ours: wire.Value(`"the default rules"`), Theirs: wire.Value(`"no default rules"`), Looser: &looser})
	}
}

// disabledLines is the verdict of each id of disabledRules: covered where the entries say off too, and weaker
// otherwise, against the entry's rules or, for an id no entry names, against the scan's.
func disabledLines(a ask, file string, s settings, at [2]int) []wire.CompareLine {
	var lines []wire.CompareLine
	for _, id := range sortedIDs(s.disabled) {
		rules, on := a.on[id]
		verdict, folders := wire.VerdictWeaker, a.folders
		if !on {
			rules = a.rules
			if off, said := a.off[id]; said {
				rules, verdict = off, wire.VerdictCovered
			}
		}
		theirs, err := json.Marshal(id + " off")
		if err != nil {
			continue
		}
		ours := wire.Value(theirs)
		if verdict == wire.VerdictWeaker {
			b, err := json.Marshal(id + " on")
			if err != nil {
				continue
			}
			ours = b
		}
		for _, rule := range rules {
			line := wire.CompareLine{File: file, Line: at[0], EndLine: at[1], Rule: rule, Folders: folders, Verdict: verdict, Ours: ours, Theirs: theirs}
			if verdict == wire.VerdictWeaker {
				looser := true
				line.Looser = &looser
			}
			lines = append(lines, line)
		}
	}
	return lines
}

// builtOff is what the built file switches off; nil where no built file is read.
func builtOff(built []wire.File) map[string]bool {
	for _, f := range built {
		if path.Base(f.Path) != presetName {
			continue
		}
		if s, err := parse(f.Data.Text(), "/built"); err == nil && s.useDefault {
			return s.disabled
		}
	}
	return nil
}

func sortedIDs[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

// why is a refusal in its own words, without where it points in a request this one is not.
func why(err error) string {
	var refused *wire.Error
	if errors.As(err, &refused) {
		return refused.Message
	}
	return err.Error()
}

// find is the first and last line of the key or header that starts a line with what, in any case: a list runs to the
// line that closes it. None found is no line.
func find(text, what string) [2]int {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		if !strings.HasPrefix(strings.ToLower(strings.TrimSpace(l)), what) {
			continue
		}
		if !strings.Contains(l, "=") {
			return [2]int{i + 1, i + 1}
		}
		for j := i; j < len(lines); j++ {
			code, _, _ := strings.Cut(lines[j], "#")
			if strings.Contains(code, "]") {
				return [2]int{i + 1, j + 1}
			}
		}
		return [2]int{i + 1, i + 1}
	}
	return [2]int{}
}

// ruleTables is the first and last line of each [[rules]] table.
func ruleTables(text string) [][2]int {
	var out [][2]int
	open := false
	for i, l := range strings.Split(text, "\n") {
		t := strings.ToLower(strings.TrimSpace(l))
		switch {
		case strings.HasPrefix(t, "[[rules]]"):
			out, open = append(out, [2]int{i + 1, i + 1}), true
		case strings.HasPrefix(t, "[") && !strings.HasPrefix(t, "[[rules."):
			open = false
		case open && t != "":
			out[len(out)-1][1] = i + 1
		}
	}
	return out
}
