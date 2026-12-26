package main

import (
	"encoding/json"
	"maps"
	"path"
	"reflect"
	"slices"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the options tsc prints for each package's folder (--showConfig) against the rule book's entries for
// it. What is compared is what is in effect, so no line of a file is named: a line is 0.

// stricterWhen is, of an option with a direction, the value that checks more. It is adapter.yaml's order.
var stricterWhen = map[string]bool{
	"strict": true, "noImplicitAny": true, "strictNullChecks": true, "strictFunctionTypes": true,
	"strictBindCallApply": true, "strictPropertyInitialization": true, "noImplicitThis": true,
	"useUnknownInCatchVariables": true, "alwaysStrict": true, "noUnusedLocals": true, "noUnusedParameters": true,
	"noImplicitReturns": true, "noFallthroughCasesInSwitch": true, "noUncheckedIndexedAccess": true,
	"exactOptionalPropertyTypes": true, "noImplicitOverride": true, "skipLibCheck": false,
}

// strictFamily are the options strict turns on.
var strictFamily = []string{
	"noImplicitAny", "strictNullChecks", "strictFunctionTypes", "strictBindCallApply",
	"strictPropertyInitialization", "noImplicitThis", "useUnknownInCatchVariables", "alwaysStrict",
}

// offByItself are the options that check nothing while no config sets them.
var offByItself = []string{
	"noUnusedLocals", "noUnusedParameters", "noImplicitReturns", "noFallthroughCasesInSwitch",
	"noUncheckedIndexedAccess", "exactOptionalPropertyTypes", "noImplicitOverride",
}

// inEffect is the compiler options of a print, or false where it is not one.
func inEffect(print wire.Result) (map[string]any, bool) {
	if print.Exit == nil || *print.Exit != 0 || print.Stdout == nil || (print.Cut != nil && *print.Cut) {
		return nil, false
	}
	var out struct {
		CompilerOptions map[string]any `json:"compilerOptions"`
	}
	if json.Unmarshal(print.Stdout.Raw(), &out) != nil || out.CompilerOptions == nil {
		return nil, false
	}
	return out.CompilerOptions, true
}

// Compare reads the runs' prints: the i-th is of the i-th of the project's own files, in the order they were
// planned, and a package takes the print of the file in its folder.
func (t Tsc) Compare(r wire.CompareRequest) (wire.CompareResponse, error) {
	var runs []wire.Result
	for _, result := range r.Results {
		if result.Kind == wire.KindRun {
			runs = append(runs, result)
		}
	}
	printed, files := map[string]wire.Result{}, map[string]string{}
	for i, f := range r.Own {
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		// of two configs in one folder the package is judged by its tsconfig.json
		if path.Base(files[dir]) == builtName {
			continue
		}
		files[dir] = f.Path
		if len(runs) == len(r.Own) {
			printed[dir] = runs[i]
		}
	}
	out := compare(r.Packages, files, printed)
	for _, f := range r.Own {
		dir := path.Dir(f.Path)
		if dir == "." {
			dir = ""
		}
		if taken := files[dir]; taken != f.Path {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: "a folder is judged by one config, and here it is " + taken})
		}
	}
	return out, nil
}

// compare holds the print of each package's folder against its entries.
func compare(packages []wire.BuildPackage, files map[string]string, printed map[string]wire.Result) wire.CompareResponse {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	for _, pkg := range packages {
		file := files[pkg.Folder]
		folders := []string{pkg.Folder}
		unread := func(why string) {
			if pkg.Folder != "" {
				why = pkg.Folder + ": " + why
			}
			out.Unread = append(out.Unread, wire.Unread{File: file, Why: why})
		}
		have, ok := inEffect(printed[pkg.Folder])
		if !ok {
			unread("tsc printed no config")
			continue
		}
		asked := map[string]bool{}
		for _, ours := range pkg.Entries {
			asked[ours.Key] = true
			var want any
			if ours.Off {
				continue
			}
			if json.Unmarshal(ours.Value, &want) != nil {
				unread("the rule book's value of " + ours.Key + " cannot be read")
				continue
			}
			got, set := have[ours.Key]
			// strict sets its family where the config names none of it.
			if !set && slices.Contains(strictFamily, ours.Key) && have["strict"] == true {
				got, set = true, true
			}
			if !set {
				if want == true && slices.Contains(offByItself, ours.Key) {
					for _, rule := range ours.Rules {
						out.Missing = append(out.Missing, wire.MissingRule{Rule: rule, Folders: folders})
					}
				} else {
					unread(ours.Key + " is not set, and what tsc takes for it is not printed")
				}
				continue
			}
			line := wire.CompareLine{File: file, Folders: folders, Verdict: wire.VerdictCovered, Ours: said(want), Theirs: said(got)}
			if !reflect.DeepEqual(want, got) {
				strict, known := stricterWhen[ours.Key]
				theirs, isBool := got.(bool)
				if !known || !isBool {
					unread("the value of " + ours.Key + " cannot be compared")
					continue
				}
				looser := theirs != strict
				line.Looser = &looser
				line.Verdict = wire.VerdictStricter
				if looser {
					line.Verdict = wire.VerdictWeaker
				}
			}
			// strict holds while each of its family does: a member set off by itself takes its checks away.
			if ours.Key == "strict" && want == true && got == true {
				theirs := map[string]any{}
				for _, member := range strictFamily {
					if have[member] == false {
						theirs[member] = false
					}
				}
				if len(theirs) > 0 {
					theirs["strict"] = true
					looser := true
					line.Theirs, line.Looser, line.Verdict = said(theirs), &looser, wire.VerdictWeaker
				}
			}
			for _, rule := range ours.Rules {
				line.Rule = rule
				out.Lines = append(out.Lines, line)
			}
		}
		// An option is a check only where it has a direction: module and target are not one.
		for _, key := range slices.Sorted(maps.Keys(have)) {
			if strict, known := stricterWhen[key]; known && !asked[key] && have[key] == strict {
				out.Lines = append(out.Lines, wire.CompareLine{File: file, Folders: folders, Verdict: wire.VerdictExtra, Theirs: said(have[key])})
			}
		}
	}
	return out
}

// said is v as a value of an answer: what was read from JSON always marshals.
func said(v any) wire.Value {
	b, _ := json.Marshal(v)
	return b
}
