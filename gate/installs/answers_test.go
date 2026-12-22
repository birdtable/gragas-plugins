package installs

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"
	"testing"
	"testing/fstest"
)

// bugAllowed names each case whose stored answer is rightly the plugin's own fault, as <plugin>/<version>/<case>,
// with why.
var bugAllowed = map[string]string{
	"jscpd/3.0.0/11-plan": "the case asks for round 1 of a plan that is done at round 0",
}

// bugAnswers says what is wrong with the stored answers of every bundle: an answer that holds "code": "bug" and
// is not in allowed, one that is not JSON, and a row of allowed that no such answer matches.
func bugAnswers(root fs.FS, allowed map[string]string) ([]string, error) {
	files, err := fs.Glob(root, "plugins/*/*/testdata/cases/*/response.json")
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return []string{"no stored answer was read"}, nil
	}
	var bad []string
	used := map[string]bool{}
	for _, f := range files {
		b, err := fs.ReadFile(root, f)
		if err != nil {
			return nil, err
		}
		var answer any
		if err := json.Unmarshal(b, &answer); err != nil {
			bad = append(bad, fmt.Sprintf("%s: not JSON: %v", f, err))
			continue
		}
		if !holdsBug(answer) {
			continue
		}
		parts := strings.Split(f, "/")
		name := path.Join(parts[1], parts[2], parts[5])
		if allowed[name] != "" {
			used[name] = true
			continue
		}
		bad = append(bad, f+`: the wanted answer holds "code": "bug", the plugin's own fault`)
	}
	for _, name := range slices.Sorted(maps.Keys(allowed)) {
		if !used[name] {
			bad = append(bad, fmt.Sprintf("the exception %s matches no case", name))
		}
	}
	return bad, nil
}

// holdsBug says whether any object of v has the key "code" with the value "bug".
func holdsBug(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		if v["code"] == "bug" {
			return true
		}
		return slices.ContainsFunc(slices.Collect(maps.Values(v)), holdsBug)
	case []any:
		return slices.ContainsFunc(v, holdsBug)
	}
	return false
}

// TestNoStoredAnswerIsABug: a case's stored answer is what its test wants, so one written by -update while the
// plugin failed would hold the fault as right.
func TestNoStoredAnswerIsABug(t *testing.T) {
	t.Parallel()
	bad, err := bugAnswers(os.DirFS("../.."), bugAllowed)
	if err != nil {
		t.Fatal(err)
	}
	for _, b := range bad {
		t.Error(b)
	}
}

// TestAStoredBugIsRed plants a bug at the top and below, an excepted one, an exception that matches no case and
// a tree with no answer.
func TestAStoredBugIsRed(t *testing.T) {
	t.Parallel()
	file := func(body string) *fstest.MapFile { return &fstest.MapFile{Data: []byte(body)} }
	tree := fstest.MapFS{
		"plugins/p/1.0.0/testdata/cases/1-plan/response.json": file(`{"code":"bug"}`),
		"plugins/p/1.0.0/testdata/cases/2-plan/response.json": file(`{"errors":[{"code": "bug"}]}`),
		"plugins/p/1.0.0/testdata/cases/3-plan/response.json": file(`{"code":"usage","text":"bug"}`),
		"plugins/p/1.0.0/testdata/cases/4-plan/response.json": file(`{"error":{"code":"bug"}}`),
	}
	bad, err := bugAnswers(tree, map[string]string{"p/1.0.0/4-plan": "planted", "p/1.0.0/3-plan": "holds no bug"})
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(bad, "\n")
	for _, want := range []string{"cases/1-plan/", "cases/2-plan/", "exception p/1.0.0/3-plan matches no case"} {
		if !strings.Contains(got, want) {
			t.Errorf("got %q, want it to name %s", got, want)
		}
	}
	if len(bad) != 3 {
		t.Errorf("got %d findings, want 3: %q", len(bad), got)
	}
	if bad, err := bugAnswers(fstest.MapFS{}, nil); err != nil || len(bad) != 1 {
		t.Errorf("a tree with no answer: got %v %v, want one finding", bad, err)
	}
}
