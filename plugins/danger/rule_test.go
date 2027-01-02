package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/go-testkit"
)

// stub stands where Danger does: it gives the rule file its globals and prints what the file failed.
const stub = `const given = JSON.parse(process.argv[2]), fails = [], tasks = []
globalThis.schedule = (f) => tasks.push(f)
globalThis.fail = (message, file) => fails.push(file + " " + message)
const names = (kind) => Object.entries(given).filter(([, f]) => f[0] === kind).map(([n]) => n)
globalThis.danger = { git: { modified_files: names("M"), created_files: names("A"), deleted_files: names("D"),
  diffForFile: async (p) => ({ before: given[p][1], after: given[p][2] }) } }
require(process.argv[3])
Promise.all(tasks.map((f) => f())).then(() => console.log(JSON.stringify(fails)), (e) => { console.error(e.message); process.exit(3) })
`

// TestTheRuleFileJudgesABump: one bump alone passes; two, or one beside another file, fail; a side read as empty
// ends the run.
func TestTheRuleFileJudgesABump(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("did not run: no node on the PATH")
	}
	script := filepath.Join(testkit.TempDir(t), "stub.js")
	if err := os.WriteFile(script, []byte(stub), 0o600); err != nil {
		t.Fatal(err)
	}
	rule, err := filepath.Abs(filepath.Join("testdata", "rule", "dangerfile.js"))
	if err != nil {
		t.Fatal(err)
	}
	run := testkit.Program(node)
	deps := func(a, b string) string {
		return `{"dependencies":{"a":"` + a + `"},"devDependencies":{"b":"` + b + `"}}`
	}
	mod := func(a, b string) string {
		return "module m\n\nrequire (\n\tx.test/a " + a + "\n\tx.test/b " + b + " // indirect\n)\n"
	}
	type file [3]string
	for name, c := range map[string]struct {
		files map[string]file
		want  []string
	}{
		"one bump":    {map[string]file{"package.json": {"M", deps("1", "1"), deps("2", "1")}}, nil},
		"two bumps":   {map[string]file{"package.json": {"M", deps("1", "1"), deps("2", "2")}}, []string{"package.json"}},
		"two in two":  {map[string]file{"package.json": {"M", deps("1", "1"), deps("2", "1")}, "web/package.json": {"M", deps("1", "1"), deps("1", "2")}}, []string{"package.json"}},
		"a go bump":   {map[string]file{"go.mod": {"M", mod("v1.0.0", "v1.0.0"), mod("v1.1.0", "v1.1.0")}}, nil},
		"with source": {map[string]file{"go.mod": {"M", mod("v1.0.0", "v1.0.0"), mod("v1.1.0", "v1.0.0")}, "go.sum": {"M"}, "vendor/x.go": {"A"}, "a.go": {"M"}, "b.go": {"D"}}, []string{"a.go", "b.go"}},
		"no bump":     {map[string]file{"package.json": {"M", deps("1", "1"), deps("1", "1")}, "a.js": {"M"}}, nil},
	} {
		given, _ := json.Marshal(c.files)
		r := run.Run(script, string(given), rule)
		var fails, got []string
		if r.Code != 0 || json.Unmarshal([]byte(r.Out()), &fails) != nil {
			t.Errorf("%s: exit %d\n%s", name, r.Code, r.Out())
			continue
		}
		for _, f := range fails {
			path, message, _ := strings.Cut(f, " ")
			if !strings.HasPrefix(message, ruleIDs[0]+": ") {
				t.Errorf("%s: %q does not begin with the rule's id", name, message)
			}
			got = append(got, path)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s fails %v, want %v", name, got, c.want)
		}
	}
	// An empty go.mod parses as one with no module, so only the rule file's own check ends this one.
	given := `{"go.mod":["M","","require x.test/a v1.0.0"]}`
	if r := run.Run(script, given, rule); r.Code != 3 {
		t.Errorf("a side read as empty: exit %d, %s", r.Code, r.Out())
	}
	if r := run.Run(script, `{}`, rule); r.Code != 3 {
		t.Errorf("a diff with no file: exit %d, %s", r.Code, r.Out())
	}
	if strings.Contains(string(ruleFile), "require(") || strings.Contains(string(ruleFile), "import ") {
		t.Error("the rule file requires or imports a module")
	}
}
