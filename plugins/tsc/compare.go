package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// compare holds the compilerOptions each of the project's own files sets to the entries of the package it lies in. It
// reads the text alone and takes no result of a run. An option a file does not set is no line, nothing missing and
// nothing unread: what is in effect, over every extends, is judged by the config read.

// stricterWhen is, of an option with a direction, the value that checks more. It is adapter.yaml's order.
var stricterWhen = map[string]bool{
	"strict": true, "noImplicitAny": true, "strictNullChecks": true, "strictFunctionTypes": true,
	"strictBindCallApply": true, "strictPropertyInitialization": true, "noImplicitThis": true,
	"useUnknownInCatchVariables": true, "alwaysStrict": true, "noUnusedLocals": true, "noUnusedParameters": true,
	"noImplicitReturns": true, "noFallthroughCasesInSwitch": true, "noUncheckedIndexedAccess": true,
	"exactOptionalPropertyTypes": true, "noImplicitOverride": true, "skipLibCheck": false,
	"allowUnreachableCode": false, "allowUnusedLabels": false, "erasableSyntaxOnly": true,
	"forceConsistentCasingInFileNames": true, "isolatedModules": true, "noPropertyAccessFromIndexSignature": true,
	"verbatimModuleSyntax": true,
}

// strictFamily are the options strict turns on in the TypeScript the plugin takes, 6.x.
var strictFamily = []string{
	"noImplicitAny", "strictNullChecks", "strictFunctionTypes", "strictBindCallApply",
	"strictPropertyInitialization", "noImplicitThis", "useUnknownInCatchVariables", "strictBuiltinIteratorReturn",
}

// option is one member of a file's compilerOptions, with the lines it starts and ends on.
type option struct {
	key       string
	value     any
	line, end int
}

// options reads a config as tsc does, with its comments and trailing commas, and gives the compilerOptions it sets in
// the order they stand. A key written twice is not read: which of the two is meant cannot be told.
func options(data []byte) ([]option, error) {
	text := plain(data)
	top, twice, err := members(text)
	if err != nil {
		return nil, fmt.Errorf("it is no config that can be read: %w", err)
	}
	if raw, ok := top["compilerOptions"]; ok && twice == "" && string(raw) != "null" {
		if _, twice, err = members(raw); err != nil {
			return nil, errors.New("its compilerOptions is no object")
		}
	}
	if twice != "" {
		return nil, fmt.Errorf("it holds the key %q twice", twice)
	}

	dec := json.NewDecoder(bytes.NewReader(text))
	lineHere := func() int { return 1 + bytes.Count(text[:dec.InputOffset()], []byte("\n")) }
	var out []option
	// members read the whole text above, so no token or value here fails.
	_, _ = dec.Token()
	for dec.More() {
		if key, _ := dec.Token(); key != "compilerOptions" {
			var skipped json.RawMessage
			_ = dec.Decode(&skipped)
			continue
		}
		if t, _ := dec.Token(); t != json.Delim('{') {
			continue
		}
		for dec.More() {
			key, _ := dec.Token()
			o := option{line: lineHere()}
			o.key, _ = key.(string)
			_ = dec.Decode(&o.value)
			o.end = lineHere()
			// tsc takes a null for an option that is not set.
			if o.value != nil {
				out = append(out, o)
			}
		}
		_, _ = dec.Token()
	}
	return out, nil
}

// Compare judges each own file by the deepest package whose folder it lies in. A file of no package, and a package
// with no file, give nothing.
func (t Tsc) Compare(r wire.CompareRequest) (wire.CompareResponse, error) {
	out := wire.CompareResponse{Lines: []wire.CompareLine{}, Missing: []wire.MissingRule{}, Unread: []wire.Unread{}}
	for _, f := range r.Own {
		var pkg *wire.BuildPackage
		for i, p := range r.Packages {
			if under(path.Dir(f.Path), p.Folder) && (pkg == nil || len(p.Folder) > len(pkg.Folder)) {
				pkg = &r.Packages[i]
			}
		}
		if pkg == nil {
			continue
		}
		set, err := options(f.Data.Raw())
		if err != nil {
			out.Unread = append(out.Unread, wire.Unread{File: f.Path, Why: err.Error()})
			continue
		}
		hold(&out, f.Path, *pkg, set)
	}
	return out, nil
}

// hold adds to out what one file's options are against its package's entries.
func hold(out *wire.CompareResponse, file string, pkg wire.BuildPackage, set []option) {
	have := map[string]option{}
	for _, o := range set {
		have[o.key] = o
	}
	line := func(at option, verdict wire.Verdict) wire.CompareLine {
		return wire.CompareLine{File: file, Line: at.line, EndLine: at.end, Folders: []string{pkg.Folder}, Verdict: verdict}
	}
	unread := func(why string) {
		out.Unread = append(out.Unread, wire.Unread{File: file, Why: why})
	}
	// A member whose entries all let it go, each off or asking for false, does not count against strict.
	let, held := map[string]bool{}, map[string]bool{}
	for _, ours := range pkg.Entries {
		switch {
		case ours.Off || string(ours.Value) == "false":
			let[ours.Key] = true
		case string(ours.Value) == "true":
			held[ours.Key] = true
		}
	}
	asked := map[string]bool{}
	for _, ours := range pkg.Entries {
		asked[ours.Key] = true
		if ours.Off {
			continue
		}
		got, ok := have[ours.Key]
		// A member of strict set false takes its checks from strict, whether the file sets strict or not.
		var off []option
		if ours.Key == "strict" {
			for _, o := range set {
				if slices.Contains(strictFamily, o.key) && o.value == false && (!let[o.key] || held[o.key]) {
					off = append(off, o)
				}
			}
		}
		if !ok && len(off) == 0 {
			continue
		}
		var want any
		if json.Unmarshal(ours.Value, &want) != nil {
			unread("the rule book's value of " + ours.Key + " cannot be read")
			continue
		}
		var l wire.CompareLine
		switch {
		case want == true && len(off) > 0:
			theirs, at := map[string]any{}, off[0]
			for _, o := range off {
				theirs[o.key] = false
			}
			if ok {
				theirs["strict"] = got.value
				if got.value != true {
					at = got
				}
			}
			looser := true
			l = line(at, wire.VerdictWeaker)
			l.Looser, l.Theirs = &looser, said(theirs)
		case !ok:
			continue
		case same(want, got.value):
			l = line(got, wire.VerdictCovered)
			l.Theirs = said(got.value)
		default:
			strict, known := stricterWhen[ours.Key]
			theirs, isBool := got.value.(bool)
			if !known || !isBool {
				unread("the value of " + ours.Key + " cannot be compared")
				continue
			}
			looser := theirs != strict
			l = line(got, wire.VerdictStricter)
			if looser {
				l.Verdict = wire.VerdictWeaker
			}
			l.Looser, l.Theirs = &looser, said(theirs)
		}
		l.Ours = said(want)
		for _, rule := range ours.Rules {
			l.Rule = rule
			out.Lines = append(out.Lines, l)
		}
	}
	// An option is a check only where it has a direction: module and target are not one.
	for _, key := range slices.Sorted(maps.Keys(have)) {
		if strict, known := stricterWhen[key]; known && !asked[key] && have[key].value == strict {
			l := line(have[key], wire.VerdictExtra)
			l.Theirs = said(strict)
			out.Lines = append(out.Lines, l)
		}
	}
}

// same says whether two values are one to tsc, which takes the name of a choice in any case.
func same(want, got any) bool {
	w, isText := want.(string)
	if g, ok := got.(string); ok && isText {
		return strings.EqualFold(w, g)
	}
	return reflect.DeepEqual(want, got)
}

// said is v as a value of an answer: what was read from JSON always marshals.
func said(v any) wire.Value {
	b, _ := json.Marshal(v)
	return b
}
