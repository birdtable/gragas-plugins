package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

// TestPlanAnswersAsTheReleasedBundleDid: every recorded plan request is answered byte for byte as 3.1.1, which read a
// rule file once for each question a plan asked of it, answered it. The recorded answers are its own.
func TestPlanAnswersAsTheReleasedBundleDid(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*-plan"))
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
			t.Errorf("%s: got %s, %s answered %s", filepath.Base(d), got, "3.1.1", want)
		}
	}
}

// TestOneReadRefusesAsTwoDid: planRules gives the rules, or the refusal, that reading the text by namesCustomLanguages
// and then by readDocuments gives.
func TestOneReadRefusesAsTwoDid(t *testing.T) {
	const rule = "id: a\nlanguage: js\n"
	cases := map[string]string{
		"a head with CRLF":                                "# gragas:preset\r\n" + rule,
		"a byte order mark after a head, a rule":          "# x\n\ufeff" + rule,
		"a byte order mark after a head, a JSON rule":     "# x\n\ufeff{\"id\":\"a\"}\n",
		"a byte order mark after a head, customLanguages": "# x\n\ufeffcustomLanguages: {}\n",
		"UTF-16LE after a head":                           "# x\n\xff\xfei\x00d\x00:\x00 \x00a\x00\n\x00",
		"UTF-16BE after a head":                           "# x\n\xfe\xff\x00i\x00d\x00:\x00 \x00a\x00\n",
		"a JSON document in the head":                     "# x\r{\"customLanguages\":{}}\r---\n{\"id\":\"a\"}\n",
	}
	for name, head := range map[string]string{
		"CR":      "# x\rcustomLanguages: {}\r---\n",
		"U+0085":  "# x\u0085customLanguages: {}\u0085---\n",
		"U+2028":  "# x\u2028customLanguages: {}\u2028---\n",
		"U+2029":  "# x\u2029customLanguages: {}\u2029---\n",
		"control": "# \x01\n",
		"no UTF8": "# \xff\n",
	} {
		cases[name+" in the head, a JSON rule"] = head + "{\"id\":\"a\"}\n"
		cases[name+" in the head, a block rule"] = head + rule
	}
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
		"JSON rules":                   "# gragas:preset\n{\"id\":\"a\",\"language\":\"js\"}\n---\n{\"id\":\"b\",\"n\":1}\n",
		"JSON customLanguages":         "{\"id\":\"a\"}\n---\n{\"CustomLanguages\":{}}\n",
		"a JSON key twice":             "{\"id\":\"a\",\"id\":\"b\"}\n",
	} {
		cases[name] = text
	}
	for name, text := range cases {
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
