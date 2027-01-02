package installs

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/birdtable/go-files/appdirs"
	"github.com/birdtable/go-proc/proc"
	"github.com/birdtable/go-testkit"
)

// run runs program in dir on stdin, with the Go settings of this process and no other variable of it.
func run(t *testing.T, program, dir string, stdin []byte, args ...string) (proc.Result, error) {
	t.Helper()
	env := proc.Bare("GOCACHE", "GOFLAGS", "GOMODCACHE", "GOPATH", "GOPRIVATE", "GOPROXY", "GOTOOLCHAIN", "GOWORK")
	// With none set, go is told a build cache below this account's cache folder, which it may not find by itself in an
	// environment this bare.
	if !slices.ContainsFunc(env, func(kv string) bool { return strings.HasPrefix(kv, "GOCACHE=") }) {
		folders, err := appdirs.Here("go-build", appdirs.Native)
		// Run has no folder in every session, and this asks for Cache alone, which is given with that error.
		if err != nil && !errors.Is(err, appdirs.ErrRun) {
			t.Fatal(err)
		}
		env = append(env, "GOCACHE="+folders.Cache)
	}
	return proc.Run(context.Background(), proc.Cmd{
		Path: program, Args: args, Dir: dir, Stdin: bytes.NewReader(stdin), Env: env,
		// A hang is the test run's to end, well before this.
		Timeout: 10 * time.Minute, MaxOutput: 8 << 20,
	})
}

// A proof of a rule hands a plugin, as its config, the files its own build wrote (gragas's proveTools). A plugin that
// refuses one of them can prove nothing.

// noFindings are the plugins with a build that give no findings, so no proof hands them a config. The list only
// shrinks.
var noFindings = map[string]string{
	"changie":         "it gives no findings",
	"goreleaser":      "it gives no findings",
	"publint":         "it gives no findings",
	"rulebook-checks": "it gives no findings",
	"vitest":          "it gives no findings",
}

// withBuild is how many plugins have a build.
const withBuild = 30

// openGaps are the plugins that refuse a file they built and are not mended yet: the refusal, and why. A plugin that
// no longer gives it is red until its row is gone, so the list only shrinks.
var openGaps = map[string]struct{ refusal, why string }{
	"vale": {"is a second", "it reads one config, and its build also writes styles"},
}

// request is a stored request of a case, as far as this test changes it.
type request struct {
	Contract int            `json:"contract"`
	Features []string       `json:"features"`
	Op       string         `json:"op"`
	Body     map[string]any `json:"body"`
}

type answer struct {
	OK *struct {
		Files []struct {
			Path string `json:"path"`
			Text string `json:"text"`
			Role string `json:"role"`
		} `json:"files"`
	} `json:"ok"`
	Error json.RawMessage `json:"error"`
	// whole is the answer as it came, for the files a plan places.
	whole any
}

// ask runs the plugin's binary on one request.
func ask(t *testing.T, binary string, r request) answer {
	t.Helper()
	in, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	res, err := run(t, binary, "", in)
	var a answer
	if jsonErr := json.Unmarshal(res.Stdout, &a); jsonErr != nil {
		t.Fatalf("the plugin gave no answer (%v, %v): %s%s", err, jsonErr, res.Stdout, res.Stderr)
	}
	if err := json.Unmarshal(res.Stdout, &a.whole); err != nil {
		t.Fatal(err)
	}
	return a
}

// placed is the path of every file an answer places, in any step.
func placed(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			out = append(out, placed(e)...)
		}
	case map[string]any:
		for k, e := range x {
			if k != "place" {
				out = append(out, placed(e)...)
				continue
			}
			files, _ := e.([]any)
			for _, f := range files {
				m, _ := f.(map[string]any)
				at, _ := m["path"].(string)
				out = append(out, at)
			}
		}
	}
	return out
}

// onTop is whether a file placed at a would be at, above or below b, in any case of letters.
func onTop(a, b string) bool {
	a, b = strings.ToLower(path.Clean(a))+"/", strings.ToLower(path.Clean(b))+"/"
	return strings.HasPrefix(a, b) || strings.HasPrefix(b, a)
}

// cases is the stored requests of op, in the order of their folders.
func cases(t *testing.T, bundle, op string) []request {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(bundle, "testdata", "cases", "*", "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	var out []request
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var r request
		// A case of a request that is no request is the plugin's own to hold.
		if json.Unmarshal(b, &r) == nil && r.Op == op && r.Body != nil {
			out = append(out, r)
		}
	}
	return out
}

func TestEveryPluginReadsTheFilesItBuilt(t *testing.T) {
	t.Parallel()
	manifests, err := filepath.Glob(filepath.Join(root, "plugins", "*", "*", "plugin.json"))
	if err != nil {
		t.Fatal(err)
	}
	gotool, err := exec.LookPath("go")
	if err != nil {
		t.Fatal(err)
	}
	built := map[string]bool{}
	for _, manifest := range manifests {
		data, err := os.ReadFile(manifest)
		if err != nil {
			t.Fatal(err)
		}
		var m struct {
			Build *struct {
				Names []string `json:"names"`
			} `json:"build"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			t.Fatalf("%s: %v", filepath.ToSlash(manifest), err)
		}
		bundle := filepath.Dir(manifest)
		name := filepath.Base(filepath.Dir(bundle))
		if m.Build == nil {
			continue
		}
		built[name] = true
		if why, out := noFindings[name]; out {
			if len(cases(t, bundle, "findings")) > 0 {
				t.Errorf("%s is left out as %q, and it has findings cases", name, why)
			}
			continue
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			// A directory as the output: the binary is named as this system names one.
			dir := testkit.TempDir(t)
			res, err := run(t, gotool, filepath.Dir(bundle), nil, "build", "-o", dir+string(filepath.Separator), ".")
			if err != nil || res.Code != 0 {
				t.Fatalf("the plugin does not build: %v\n%s%s", err, res.Stdout, res.Stderr)
			}
			binaries, err := filepath.Glob(filepath.Join(dir, "*"))
			if err != nil || len(binaries) != 1 {
				t.Fatalf("the build wrote %q (%v), not one binary", binaries, err)
			}
			plan, found := planOf(t, binaries[0], bundle)
			if !found {
				t.Fatal("no stored plan of a run is answered, so there is none to hand the built files to")
			}
			handed, refused := 0, 0
			gap, open := openGaps[name]
			for i, build := range cases(t, bundle, "build") {
				if !rootAlone(build) {
					continue
				}
				got := ask(t, binaries[0], build)
				if got.OK == nil {
					continue
				}
				config := []map[string]any{}
				for _, f := range got.OK.Files {
					if f.Role == "built" {
						config = append(config, map[string]any{"path": f.Path, "data": map[string]string{"text": f.Text}})
					}
				}
				if len(config) == 0 {
					continue
				}
				handed++
				r := plan
				r.Body = map[string]any{}
				for k, v := range plan.Body {
					r.Body[k] = v
				}
				r.Body["config"] = config
				delete(r.Body, "config_path")
				// As proveTools does: a tool with one name is told to load it, one with several is told none.
				if len(m.Build.Names) == 1 {
					r.Body["config_path"] = m.Build.Names[0]
				}
				switch a := ask(t, binaries[0], r); {
				case a.OK != nil:
					// A proof lays the config set down first, and a step writes over no file.
					for _, at := range placed(a.whole) {
						for _, c := range config {
							if held, _ := c["path"].(string); onTop(at, held) {
								t.Errorf("build case %d: the plan places %s on %s of the config set", i, at, held)
							}
						}
					}
				case open && strings.Contains(string(a.Error), gap.refusal):
					refused++
					t.Logf("build case %d: an open gap, as %s: %s", i, gap.why, a.Error)
				default:
					t.Errorf("build case %d: the plugin refuses the files it built: %s", i, a.Error)
				}
			}
			if handed == 0 {
				t.Error("no stored build writes a built file")
			}
			if open && refused == 0 {
				t.Errorf("%s is named as an open gap, as %s, and no build gets that refusal: take its row out", name, gap.why)
			}
		})
	}
	for name := range openGaps {
		if !built[name] {
			t.Errorf("%s is named as an open gap, and it is no plugin with a build", name)
		}
	}
	for name := range noFindings {
		if !built[name] {
			t.Errorf("%s is left out, and it is no plugin with a build", name)
		}
	}
	// A walk that found fewer would pass over the rest in silence.
	if len(built) != withBuild {
		t.Errorf("%d plugins have a build, want %d", len(built), withBuild)
	}
}

// rootAlone is whether a build is one a proof could ask: of the root package, over no file of a project's own.
func rootAlone(r request) bool {
	packages, _ := r.Body["packages"].([]any)
	own, _ := r.Body["own"].([]any)
	return len(own) == 0 && !slices.ContainsFunc(packages, func(p any) bool {
		m, _ := p.(map[string]any)
		return m["folder"] != ""
	})
}

// planOf is the first stored plan of a run that the plugin answers.
func planOf(t *testing.T, binary, bundle string) (request, bool) {
	t.Helper()
	for _, r := range cases(t, bundle, "plan") {
		if r.Body["for"] == "run" && ask(t, binary, r).OK != nil {
			return r, true
		}
	}
	return request{}, false
}
