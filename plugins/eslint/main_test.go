package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

const bundle = "1.0.3"

// answer is what the plugin says to one request: the same ServeIO the wasm module runs on its stdin and stdout.
func answer(t *testing.T, request []byte) []byte {
	t.Helper()
	p, err := New()
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	plugin.ServeIO(bytes.NewReader(request), &out, p)
	return out.Bytes()
}

func decode(t *testing.T, b []byte) any {
	t.Helper()
	var v any
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatalf("not JSON: %v: %s", err, b)
	}
	return v
}

// TestCases replays each testdata case: the response is the one committed, a second run gives the same bytes, and a
// field the contract does not know in the request changes nothing.
func TestCases(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*"))
	if err != nil || len(dirs) == 0 {
		t.Fatalf("no cases (%v)", err)
	}
	for _, d := range dirs {
		t.Run(filepath.Base(d), func(t *testing.T) {
			req, err := os.ReadFile(filepath.Join(d, "request.json"))
			if err != nil {
				t.Fatal(err)
			}
			want, err := os.ReadFile(filepath.Join(d, "response.json"))
			if err != nil {
				t.Fatal(err)
			}
			got := answer(t, req)
			if !reflect.DeepEqual(decode(t, got), decode(t, want)) {
				t.Fatalf("response differs\n got: %s\nwant: %s", got, want)
			}
			if again := answer(t, req); !bytes.Equal(got, again) {
				t.Fatalf("a second run gave other bytes\n first: %s\nsecond: %s", got, again)
			}
			var env map[string]any
			if err := json.Unmarshal(req, &env); err != nil {
				t.Fatal(err)
			}
			env["unknown_extra"] = true
			if body, ok := env["body"].(map[string]any); ok {
				body["unknown_extra"] = true
			}
			extra, _ := json.Marshal(env)
			if more := answer(t, extra); !bytes.Equal(got, more) {
				t.Fatalf("an unknown field changed the answer\n plain: %s\n extra: %s", got, more)
			}
		})
	}
}

// TestManifestDigest: the manifest's wasm digest is the one of the plugin.wasm beside it.
func TestManifestDigest(t *testing.T) {
	wasm, err := os.ReadFile(filepath.Join(bundle, "plugin.wasm"))
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(wasm)
	want := "wasm: sha256:" + hex.EncodeToString(sum[:])
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(man), "\n"+want+"\n") {
		t.Fatalf("plugin.yaml does not carry %q: rebuild plugin.wasm (see README.md) and write its digest", want)
	}
}

// TestPresetGolden: the preset answer of case 8, written as gragas prints a preset, is byte for byte the golden taken
// from gragas on release-1 (internal/core/api/testdata/presets/eslint.golden), less the line gragas adds for the install
// hint, which is not the plugin's.
func TestPresetGolden(t *testing.T) {
	req, err := os.ReadFile(filepath.Join(bundle, "testdata", "cases", "8-preset", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var resp struct {
		Ok struct {
			Files []struct{ Path, Text string }
			Notes []string
		}
	}
	if err := json.Unmarshal(answer(t, req), &resp); err != nil {
		t.Fatal(err)
	}
	var got strings.Builder
	for _, f := range resp.Ok.Files {
		got.WriteString("=== " + f.Path + " (eslint, copy-once false)\n" + f.Text)
	}
	for _, n := range resp.Ok.Notes {
		got.WriteString("note: " + n + "\n")
	}
	want, err := os.ReadFile(filepath.Join(bundle, "testdata", "golden", "preset.golden"))
	if err != nil {
		t.Fatal(err)
	}
	if got.String() != string(want) {
		t.Fatalf("the preset differs from the golden\n got: %q\nwant: %q", got.String(), want)
	}
}

// declaresConfigLoadsCode is whether a manifest's text carries the top-level key config_loads_code with the value true,
// the declaration the engine reads to run every config of the tool at the sandboxed level.
func declaresConfigLoadsCode(manifest string) bool {
	for _, line := range strings.Split(manifest, "\n") {
		if line == "config_loads_code: true" {
			return true
		}
	}
	return false
}

// TestManifestDeclaresConfigLoadsCode: an ESLint config is code (a flat config is a JS module, and a plugin it names
// runs), so the manifest says so and the engine reads every config of the tool sandboxed. Two plants run the same check
// over a manifest without the line and over one that says false, and both must fail it.
func TestManifestDeclaresConfigLoadsCode(t *testing.T) {
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !declaresConfigLoadsCode(string(man)) {
		t.Fatalf("plugin.yaml does not declare config_loads_code: true")
	}
	var without []string
	for _, line := range strings.Split(string(man), "\n") {
		if !strings.HasPrefix(line, "config_loads_code") {
			without = append(without, line)
		}
	}
	if declaresConfigLoadsCode(strings.Join(without, "\n")) {
		t.Fatalf("the check passes a manifest that does not declare config_loads_code")
	}
	if declaresConfigLoadsCode(strings.Replace(string(man), "config_loads_code: true", "config_loads_code: false", 1)) {
		t.Fatalf("the check passes a manifest that declares config_loads_code: false")
	}
}

// TestManifestNeedsOffEntries: ESLint's off word is 0 and its preset writes a rule switched off as an entry with
// no severity (the SDK's off-entries feature, v0.6.0), so the manifest needs the feature and an engine without it
// refuses the plugin at open. A plant with the line removed must fail the check.
func TestManifestNeedsOffEntries(t *testing.T) {
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	has := func(text string) bool {
		for _, line := range strings.Split(text, "\n") {
			if line == "needs: [off-entries]" {
				return true
			}
		}
		return false
	}
	if !has(string(man)) {
		t.Fatalf("plugin.yaml does not need off-entries")
	}
	if has(strings.Replace(string(man), "needs: [off-entries]", "needs: []", 1)) {
		t.Fatalf("the check passes a manifest that needs nothing")
	}
}

// exact is a package an npm install names at one release: a name, optionally scoped, then @ and a version of three
// numbers. A bare name, a dist-tag such as latest, a range and a prerelease are not.
var exact = regexp.MustCompile(`^(@[a-z0-9][a-z0-9._-]*/)?[a-z0-9][a-z0-9._-]*@(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// installWords reads the install words of a manifest (one flow line, `  install: [...]`) or of the adapter (a block
// list under `    install:`), and nil when there is none.
func installWords(text string) []string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if rest, ok := strings.CutPrefix(trimmed, "install: ["); ok {
			rest = strings.TrimSuffix(rest, "]")
			var words []string
			for _, w := range strings.Split(rest, ",") {
				words = append(words, strings.Trim(strings.TrimSpace(w), `"`))
			}
			return words
		}
		if trimmed == "install:" {
			var words []string
			for _, item := range lines[i+1:] {
				w, ok := strings.CutPrefix(strings.TrimSpace(item), "- ")
				if !ok {
					break
				}
				words = append(words, strings.Trim(w, `"`))
			}
			return words
		}
	}
	return nil
}

// pinned says why an install's words do not name each package at one release, or "" when they do: npm install with
// --save-exact, so the package.json it writes holds no range either, and every package word exact.
func pinned(words []string) string {
	if len(words) < 3 || words[0] != "npm" || words[1] != "install" {
		return fmt.Sprintf("the install is not an npm install: %q", words)
	}
	saveExact, packages := false, 0
	for _, w := range words[2:] {
		switch {
		case w == "--save-exact":
			saveExact = true
		case strings.HasPrefix(w, "-"):
		case exact.MatchString(w):
			packages++
		default:
			return fmt.Sprintf("the install names %q, which is not one exact release", w)
		}
	}
	if !saveExact {
		return "the install has no --save-exact, so package.json would hold a range"
	}
	if packages == 0 {
		return "the install names no package"
	}
	return ""
}

// TestInstallIsPinned: the install init prints for a project to run names each package at one exact release, in the
// manifest and in the embedded adapter alike, so no project takes whatever is newest on the day (supply.age.1). Each
// plant (a dist-tag, a range, a bare name, no --save-exact) must fail the check.
func TestInstallIsPinned(t *testing.T) {
	man, err := os.ReadFile(filepath.Join(bundle, "plugin.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	fromManifest, fromAdapter := installWords(string(man)), installWords(string(adapter))
	if why := pinned(fromManifest); why != "" {
		t.Fatalf("plugin.yaml: %s", why)
	}
	if !reflect.DeepEqual(fromManifest, fromAdapter) {
		t.Fatalf("plugin.yaml installs %q and the embedded adapter %q", fromManifest, fromAdapter)
	}
	plants := map[string]func([]string) []string{
		"a dist-tag":  func(w []string) []string { return swap(w, "eslint@10.16.0", "eslint@latest") },
		"a range":     func(w []string) []string { return swap(w, "@eslint/js@10.0.1", "@eslint/js@^10.0.1") },
		"a bare name": func(w []string) []string { return swap(w, "eslint@10.16.0", "eslint") },
		"no --save-exact": func(w []string) []string {
			var out []string
			for _, x := range w {
				if x != "--save-exact" {
					out = append(out, x)
				}
			}
			return out
		},
	}
	for name, plant := range plants {
		if pinned(plant(fromManifest)) == "" {
			t.Errorf("the check passes an install with %s", name)
		}
	}
}

// swap is words with the one word from replaced by to; the test fails at the plant's check if from is not there.
func swap(words []string, from, to string) []string {
	out := make([]string, len(words))
	for i, w := range words {
		if w == from {
			w = to
		}
		out[i] = w
	}
	return out
}
