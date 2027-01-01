package npmcheck

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/contract"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheLockedTypeScriptsOwnRunIsCounted: what the locked TypeScript prints with --extendedDiagnostics goes through
// the plugin's report operation. Risk: a closing block, a diagnostic line or a config fault of another form than the
// plugin reads, which would be an error on every real report or, worse, a zero.
func TestTheLockedTypeScriptsOwnRunIsCounted(t *testing.T) {
	tool, home := t.TempDir(), t.TempDir()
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

	plugin := filepath.Join(t.TempDir(), "plugin")
	if out, err := exec.Command("go", "build", "-o", plugin, "..").CombinedOutput(); err != nil {
		t.Fatalf("the plugin did not build: %v\n%s", err, out)
	}

	const (
		strict = `{"compilerOptions": {"strict": true}, "files": ["src/a.ts", ".sst/platform/b.ts"]}`
		// Both are errors under strict alone: a parameter with no type, and null as a number.
		bad  = "export function one(x) {\n  return x;\n}\nexport const two: number = null;\n"
		good = "export const one: number = 1;\n"
	)
	packages := []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{
		Key: "strict", Value: json.RawMessage("true"), Rules: []string{"ts.compiler.1"}}}}}}

	for _, c := range []struct {
		name, config, source string
		code                 string // a code the output must hold, or ""
		refused, unchecked   bool
		counts               []wire.RuleCount
	}{
		{name: "faulty", config: strict, source: bad, code: "TS7006", counts: []wire.RuleCount{{Rule: "ts.compiler.1", Path: "src/a.ts", Count: 2}}},
		{name: "clean", config: strict, source: good, counts: []wire.RuleCount{}},
		{name: "syntax error", config: strict, source: "export const one: number = ;\n", code: "TS1109", refused: true, unchecked: true},
		{name: "composite without incremental", config: `{"compilerOptions": {"composite": true, "incremental": false}, "files": ["src/a.ts", ".sst/platform/b.ts"]}`,
			source: good, code: "TS6379", refused: true},
	} {
		project, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		write(t, filepath.Join(project, "tsconfig.json"), c.config)
		write(t, filepath.Join(project, "src", "a.ts"), c.source)
		// A file below .sst/ with an error of its own, which is not counted.
		write(t, filepath.Join(project, ".sst", "platform", "b.ts"), "export const three: number = \"three\";\n")
		_, out := run(t, project, home, "node", bin, "--noEmit", "--pretty", "false", "--extendedDiagnostics")
		t.Logf("%s: tsc printed\n%s", c.name, out)
		if !strings.Contains(out, c.code) || !strings.Contains(out, "TS2322") && !c.refused {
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
	cmd := exec.Command(plugin)
	cmd.Stdin = bytes.NewReader(request)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("the plugin did not answer: %v", err)
	}
	var answer wire.Response
	if err := json.Unmarshal(out, &answer); err != nil {
		t.Fatalf("the plugin's answer does not read: %v\n%s", err, out)
	}
	return answer
}
