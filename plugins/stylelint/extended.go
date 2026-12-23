package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The probe's print holds what the rules are for one .css file. An override of something the project's config extends
// can give another file other rules, so two things end a run as not run: an object under `extends` with overrides of
// its own, and, where `extends` names a package, a fixture whose own print differs from the probe's.

// packaged is the member the wrapper adds to a print where a JavaScript config names something under `extends`.
const packaged = "gragasPackaged"

// quotedText is one closed JavaScript text or template at the start.
var quotedText = regexp.MustCompile(`^(?:"(?:[^"\\\n\r]|\\(?s:.))*"|'(?:[^'\\\n\r]|\\(?s:.))*'|\x60(?:[^\x60\\]|\\(?s:.))*\x60)`)

// mostPrints is the most fixtures a round can print one by one: a plan has no more steps.
const mostPrints = 16

// extended walks what stands under `extends`: the members that hold overrides, and whether anything is named there.
func extended(value any, at string, found *[]string) (named bool) {
	list, isList := value.([]any)
	if !isList {
		list = []any{value}
	}
	for i, one := range list {
		here := at
		if isList {
			here = fmt.Sprintf("%s.%d", at, i)
		}
		switch t := one.(type) {
		case nil:
		default:
			// What the walk cannot read may hold overrides.
			*found = append(*found, here)
		case string:
			named = true
		case map[string]any:
			if _, ok := t["overrides"]; ok {
				*found = append(*found, here+".overrides")
			}
			if under, ok := t["extends"]; ok && extended(under, here+".extends", found) {
				named = true
			}
		}
	}
	return named
}

// underExtends reads a JSON or YAML config's `extends`; of a JavaScript config the wrapper has said it in the print.
func underExtends(print []byte, config []wire.Config, name string) (named bool, why string) {
	if javascript(name) {
		var doc struct {
			Named bool `json:"gragasPackaged"`
		}
		_ = json.Unmarshal(print, &doc)
		// A missing mark does not show that no name was resolved, so the word in the code counts too.
		_, text := ownData(config, name)
		return doc.Named || strings.Contains(code(text), "extends"), ""
	}
	_, text := ownData(config, name)
	own, ok := readDoc(text)
	if !ok {
		return false, "the extends of " + name + " cannot be read"
	}
	under, ok := own["extends"]
	if !ok {
		return false, ""
	}
	var found []string
	named = extended(under, "extends", &found)
	if len(found) > 0 {
		return named, "the config cannot be printed whole, at " + strings.Join(found, ", ")
	}
	return named, ""
}

// code is a JavaScript text without its comments and without its texts, but for a text that is the word extends alone,
// as a quoted key is, or holds a `{`, as a text of JSON does. No pattern, template substitution, HTML comment or
// unclosed part is followed: a text with one is returned whole, so that every word in it counts.
func code(text string) string {
	if strings.Contains(text, "<!--") || strings.Contains(text, "-->") {
		return text
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		rest := text[i:]
		switch {
		case strings.HasPrefix(rest, "//"):
			end := strings.IndexAny(rest, "\n\r\u2028\u2029")
			if end < 0 {
				return out.String()
			}
			i += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				return text
			}
			out.WriteByte(' ')
			i += end + 4
		case rest[0] == '/':
			return text
		case rest[0] == '"' || rest[0] == '\'' || rest[0] == '`':
			one := quotedText.FindString(rest)
			if one == "" || rest[0] == '`' && strings.Contains(one, "${") {
				return text
			}
			if inner := one[1 : len(one)-1]; inner == "extends" || strings.Contains(inner, "{") {
				out.WriteString(one)
			} else {
				out.WriteByte(' ')
			}
			i += len(one)
		default:
			out.WriteByte(rest[0])
			i++
		}
	}
	return out.String()
}

// namesPackage says whether the fixtures have to be printed one by one. It is asked of a print that unchecked took.
func namesPackage(print *wire.Result, config []wire.Config) bool {
	name, err := configPath(config)
	if err != nil || name == "" {
		return false
	}
	named, _ := underExtends(print.Stdout.Raw(), config, name)
	return named
}

func tooMany(fixtures int) string {
	return fmt.Sprintf("the config names a package in extends, and its %d files are more than the %d that can each be printed and compared", fixtures, mostPrints)
}

// differs says why the fixtures' own prints do not allow the probe's to be run, "" where each equals it.
func differs(probe *wire.Result, prints []wire.Result, fixtures []string, dir string) string {
	if len(prints) != len(fixtures) {
		return "the config was not printed for each file"
	}
	var want any
	if err := json.Unmarshal(probe.Stdout.Raw(), &want); err != nil {
		return "Stylelint printed no config: " + err.Error()
	}
	for i, one := range prints {
		var got any
		if one.Exit == nil || *one.Exit != 0 || one.Stdout == nil || (one.Cut != nil && *one.Cut) || json.Unmarshal(one.Stdout.Raw(), &got) != nil {
			return fmt.Sprintf("Stylelint did not print the config for %s: %s", fixtures[i], said(&one, dir))
		}
		if !reflect.DeepEqual(want, got) {
			return fmt.Sprintf("the config is not the same for %s as for a .css file, so it cannot be checked with one printed config", fixtures[i])
		}
	}
	return ""
}

// withoutMark is the print as Stylelint is to read it.
func withoutMark(print []byte) []byte {
	var doc map[string]json.RawMessage
	if json.Unmarshal(print, &doc) != nil || doc[packaged] == nil {
		return print
	}
	delete(doc, packaged)
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetEscapeHTML(false)
	if encoder.Encode(doc) != nil {
		return print
	}
	return out.Bytes()
}

// runsOf is the runs among what was gathered, in order.
func runsOf(have []wire.Result) []wire.Result {
	var runs []wire.Result
	for _, r := range have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	return runs
}

// eachPrinted is one print for each fixture. None places a file: what round 0 placed is still there, and a step
// places a file only where none is.
func eachPrinted(name string, fixtures []string) []wire.Step {
	steps := make([]wire.Step, 0, len(fixtures))
	for _, f := range fixtures {
		run := printing(name)
		run.Argv[1] = "{scratch}/" + f
		run.Place = nil
		steps = append(steps, wire.Step{Run: run})
	}
	return steps
}
