package npmcheck

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

// TestTheLockedTypeScriptLeavesOutWhatTheCasesSay holds testdata/except/cases.json to the locked TypeScript: what it
// prints of each config, read through one that extends it as the plugin reads it, and which files it checks.
func TestTheLockedTypeScriptLeavesOutWhatTheCasesSay(t *testing.T) {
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
	data, err := os.ReadFile(filepath.Join("..", "testdata", "except", "cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var held struct {
		Files []string
		Cases []struct {
			Config  json.RawMessage
			Bases   map[string]json.RawMessage
			Printed map[string]any
			Left    []string
		}
	}
	if err := json.Unmarshal(data, &held); err != nil {
		t.Fatal(err)
	}
	if len(held.Cases) == 0 {
		t.Fatal("cases.json holds no case")
	}
	for _, one := range held.Cases {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		put := func(name, text string) {
			if err := os.MkdirAll(filepath.Dir(filepath.Join(dir, name)), 0o700); err != nil {
				t.Fatal(err)
			}
			write(t, filepath.Join(dir, name), text)
		}
		for _, f := range held.Files {
			put(f, "export {}\n")
		}
		put("tsconfig.json", string(one.Config))
		for name, text := range one.Bases {
			put(name, string(text))
		}
		put("gragas-showconfig.json", `{"extends":"./tsconfig.json","files":["gragas-showconfig.ts"]}`)
		put("gragas-showconfig.ts", "")
		code, out := run(t, dir, home, "node", bin, "--showConfig", "-p", "gragas-showconfig.json")
		if code != 0 {
			t.Fatalf("%s: --showConfig exited %d:\n%s", one.Config, code, out)
		}
		var shown map[string]any
		if err := json.Unmarshal([]byte(strings.ReplaceAll(out, dir, "/scratch")), &shown); err != nil {
			t.Fatalf("%s: %v:\n%s", one.Config, err, out)
		}
		printed := map[string]any{}
		for _, key := range []string{"include", "exclude"} {
			if v, ok := shown[key]; ok {
				printed[key] = v
			}
		}
		options, _ := shown["compilerOptions"].(map[string]any)
		kept := map[string]any{}
		for _, key := range []string{"allowJs", "outDir"} {
			if v, ok := options[key]; ok {
				kept[key] = v
			}
		}
		if len(kept) > 0 {
			printed["compilerOptions"] = kept
		}
		if !reflect.DeepEqual(printed, one.Printed) {
			t.Errorf("%s: tsc prints %v, cases.json says %v", one.Config, printed, one.Printed)
		}
		code, out = run(t, dir, home, "node", bin, "--noEmit", "--listFilesOnly", "-p", "tsconfig.json")
		if code != 0 {
			t.Fatalf("%s: --listFilesOnly exited %d:\n%s", one.Config, code, out)
		}
		checked := strings.Split(strings.ReplaceAll(out, dir+"/", ""), "\n")
		js := options["allowJs"] == true
		var left []string
		for _, f := range held.Files {
			// tsc takes no JavaScript without allowJs, which is no difference. Below an output folder where no include
			// stands, what the default leaves out is not said.
			out, _ := kept["outDir"].(string)
			unsaid := out != "" && shown["include"] == nil && strings.HasPrefix(f, strings.TrimPrefix(out, "./")+"/")
			if !slices.Contains(checked, f) && (js || filepath.Ext(f) != ".js") && !unsaid {
				left = append(left, f)
			}
		}
		if !slices.Equal(left, one.Left) && len(left)+len(one.Left) > 0 {
			t.Errorf("%s: tsc leaves out %q, cases.json says %q", one.Config, left, one.Left)
		}
	}
}
