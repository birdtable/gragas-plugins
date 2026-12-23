package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// released is the last bundle that read a rule file once for each question a plan asked of it. Its recorded answers
// are the old ones.
const released = "3.1.1"

// TestPlanAnswersAsTheReleasedBundleDid: every recorded plan request is answered byte for byte as 3.1.1 answered it.
func TestPlanAnswersAsTheReleasedBundleDid(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(released, "testdata", "cases", "*-plan"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no plan cases (%v)", err)
	}
	for _, d := range dirs {
		req, err := os.ReadFile(filepath.Join(d, "request.json"))
		if err != nil {
			t.Fatal(err)
		}
		want, err := os.ReadFile(filepath.Join(d, "response.json"))
		if err != nil {
			t.Fatal(err)
		}
		if got := answer(t, req); !bytes.Equal(got, want) {
			t.Errorf("%s: got %s, %s answered %s", filepath.Base(d), got, released, want)
		}
	}
}

// TestOneReadRefusesAsTwoDid: planRules gives the rules, or the refusal, that reading the text by namesCustomLanguages
// and then by readDocuments gives.
func TestOneReadRefusesAsTwoDid(t *testing.T) {
	const rule = "id: a\nlanguage: js\n"
	for name, text := range map[string]string{
		"empty":                        "",
		"one rule":                     rule,
		"marked":                       "# gragas:preset\n" + rule + "---\nid: b\nlanguage: py\n",
		"not YAML":                     rule + "---\n{\n",
		"a list":                       "- a\n",
		"a scalar":                     "a\n",
		"an empty document":            rule + "---\n",
		"a key twice":                  "# gragas:preset\nid: a\nid: b\n",
		"a key that is no string":      "1: a\n",
		"an anchor and an alias":       "id: &x a\nlanguage: *x\n",
		"customLanguages":              rule + "---\ncustomLanguages: {}\n",
		"customLanguages in capitals":  "CUSTOMLANGUAGES: {}\n",
		"customLanguages merged":       "<<: {customLanguages: {}}\n",
		"customLanguages before a bad": "customLanguages: {}\n---\n- a\n",
		"a bad before customLanguages": "- a\n---\ncustomLanguages: {}\n",
		"a language that is no string": "id: a\nlanguage: [js]\n",
		"a value JSON cannot hold":     "id: a\nn: .nan\n",
	} {
		t.Run(name, func(t *testing.T) {
			custom, wantErr := namesCustomLanguages(text)
			_, wantRules, bad := readDocuments(text)
			if bad != nil {
				wantErr = bad
			}
			want := ""
			switch {
			case custom:
				want = "rules.yml holds customLanguages, which names code ast-grep would load"
			case wantErr != nil:
				want = "rules.yml is not one rule to a YAML document: " + wantErr.Error()
			}
			rules, err := planRules("/at", text)
			if want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				if !json.Valid(rules) || !bytes.Equal(rules, wantRules) {
					t.Errorf("rules %s, want %s", rules, wantRules)
				}
				return
			}
			if err == nil || refusedAt(err) != "/at" || !bytes.Contains([]byte(err.Error()), []byte(want)) {
				t.Errorf("got %v, want a refusal at /at: %s", err, want)
			}
		})
	}
}
