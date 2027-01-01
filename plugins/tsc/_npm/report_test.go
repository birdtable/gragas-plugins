package npmcheck

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/go-files/appdirs"
	"github.com/birdtable/go-files/confine"
	"github.com/birdtable/go-testkit"
	"github.com/birdtable/gragas-plugin-sdk/contract"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheLockedTypeScriptsOwnRunIsCounted: what the locked TypeScript prints with --extendedDiagnostics goes through
// the plugin's report operation. Risk: a closing block, a diagnostic line or a config fault of another form than the
// plugin reads, which would be an error on every real report or, worse, a zero.
func TestTheLockedTypeScriptsOwnRunIsCounted(t *testing.T) {
	tool, home := testkit.TempDir(t), testkit.TempDir(t)
	for _, name := range []string{"package.json", "package-lock.json"} {
		b, err := os.ReadFile(filepath.Join("..", "..", "..", "tools", "eslint", name))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(tool, name), string(b))
	}
	if code, out := run(t, tool, home, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund"); code != 0 {
		t.Fatalf("npm ci exited %d:\n%s", code, out)
	}
	bin := filepath.Join(tool, "node_modules", "typescript", "bin", "tsc")

	plugin := filepath.Join(testkit.TempDir(t), "plugin")
	buildPlugin(t, plugin)

	const (
		strict = `{"compilerOptions": {"strict": true}, "files": ["src/a.ts", ".sst/platform/b.ts"]}`
		// Both are errors under strict alone: a parameter with no type, and null as a number.
		bad  = "export function one(x) {\n  return x;\n}\nexport const two: number = null;\n"
		good = "export const one: number = 1;\n"
		// An error only under noUncheckedIndexedAccess, one of the strictest options: strict alone passes it.
		indexed = "export function first(all: string[]): string {\n  return all[0];\n}\n"
		alone   = `{"compilerOptions": {"strict": true}, "files": ["src/a.ts"]}`
		most    = `{"compilerOptions": {"strict": true, "noUncheckedIndexedAccess": true}, "files": ["src/a.ts"]}`
	)
	packages := []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
		Key: "strict", Target: "source", Severity: wire.SeverityError, Value: json.RawMessage("true"),
		Rules: []string{"ts.compiler.1"}}, Files: []string{}, Exempt: []string{}}}}}

	for _, c := range []struct {
		name, config, source string
		code                 string // a code the output must hold, or ""
		refused, unchecked   bool
		// quiet is a run that has no diagnostic at all.
		quiet  bool
		counts []wire.RuleCount
	}{
		{name: "faulty", config: strict, source: bad, code: "TS7006", counts: []wire.RuleCount{{Rule: "ts.compiler.1", Path: "src/a.ts", Count: 2}}},
		{name: "clean", config: alone, source: good, quiet: true, counts: []wire.RuleCount{}},
		{name: "under the strictest options", config: most, source: indexed, code: "TS2322", counts: []wire.RuleCount{{Rule: "ts.compiler.1", Path: "src/a.ts", Count: 1}}},
		// The control: without them the same file is clean and counts nothing, and the report does not say which it was.
		{name: "without the strictest options", config: alone, source: indexed, quiet: true, counts: []wire.RuleCount{}},
		{name: "only .sst has a fault", config: strict, source: good, counts: []wire.RuleCount{}},
		{name: "syntax error", config: strict, source: "export const one: number = ;\n", code: "TS1109", refused: true, unchecked: true},
		{name: "composite without incremental", config: `{"compilerOptions": {"composite": true, "incremental": false}, "files": ["src/a.ts", ".sst/platform/b.ts"]}`,
			source: good, code: "TS6379", refused: true},
	} {
		project, err := confine.Resolve(testkit.TempDir(t))
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(project, "tsconfig.json"), c.config)
		write(t, filepath.Join(project, "src", "a.ts"), c.source)
		// A file below .sst/ with an error of its own, which is not counted.
		write(t, filepath.Join(project, ".sst", "platform", "b.ts"), "export const three: number = \"three\";\n")
		_, out := run(t, project, home, "node", bin, "--noEmit", "--pretty", "false", "--extendedDiagnostics")
		t.Logf("%s: tsc printed\n%s", c.name, out)
		if !strings.Contains(out, c.code) || c.quiet == strings.Contains(out, "error TS") && !c.refused {
			t.Errorf("%s: the output does not hold what the case is about", c.name)
		}

		// The plugin takes the line's absence as "no types were checked".
		if checked := strings.Contains(out, "Check time:"); c.name != "composite without incremental" && checked == c.unchecked {
			t.Errorf("%s: a Check time line: %v", c.name, checked)
		}

		answer := reportOf(t, plugin, project, packages, out)
		if c.refused {
			if answer.Error == nil {
				t.Errorf("%s: counted as %s", c.name, answer.OK)
			}
			continue
		}
		var got wire.ReportResponse
		if answer.Error != nil {
			t.Errorf("%s: %s", c.name, answer.Error.Message)
		} else if err := json.Unmarshal(answer.OK, &got); err != nil {
			t.Fatal(err)
		} else if !reflect.DeepEqual(got.Counts, c.counts) || len(got.Unknown) != 0 {
			t.Errorf("%s: counts %+v, unknown %v, want %+v", c.name, got.Counts, got.Unknown, c.counts)
		}

		// The same output without its last line is a cut report.
		cut := out[:strings.LastIndex(strings.TrimRight(out, "\n"), "\n")+1]
		if answer := reportOf(t, plugin, project, packages, cut); answer.Error == nil {
			t.Errorf("%s, cut: counted as %s", c.name, answer.OK)
		}
	}
}

// buildPlugin builds the plugin in the folder above into the file at. go gets the variables that name
// the person's folders, below which it finds its caches, and its own.
func buildPlugin(t *testing.T, at string) {
	t.Helper()
	tool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	var env []string
	for _, name := range append(appdirs.Vars(), "PATH", "GOROOT", "GOCACHE", "GOPATH", "GOMODCACHE", "GOENV", "GOFLAGS",
		"GOWORK", "GOPROXY", "GOPRIVATE", "GONOSUMDB", "GOTOOLCHAIN") {
		if v, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+v)
		}
	}
	if r := testkit.Program(tool).Env(env...).Run("build", "-o", at, ".."); r.Code != 0 {
		t.Fatalf("the plugin did not build: exit %d\n%s", r.Code, r.Out())
	}
}

// reportOf asks the built plugin to count a report.
func reportOf(t *testing.T, plugin, root string, packages []wire.BuildPackage, report string) wire.Response {
	t.Helper()
	request, err := json.Marshal(map[string]any{
		"contract": contract.Version, "features": []string{}, "op": wire.OpReport,
		"body": wire.ReportRequest{ToolVersion: "6.0.3", Root: root, Packages: packages,
			Report: wire.File{Path: "tsc.txt", Data: wire.Bytes{Data: []byte(report)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	r := testkit.Program(plugin).RunInput(string(request))
	if r.Code != 0 {
		t.Fatalf("the plugin did not answer: exit %d: %s", r.Code, r.Stderr)
	}
	out := []byte(r.Stdout)
	var answer wire.Response
	if err := json.Unmarshal(out, &answer); err != nil {
		t.Fatalf("the plugin's answer does not read: %v\n%s", err, out)
	}
	return answer
}
