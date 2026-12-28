package npmcheck

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestPartsOfOneSettingBothHold: one part of a shared setting holds in every file, another in a theme folder, and it is
// left out of one folder below. The locked Stylelint reports each part where it holds. Risk: an override of the
// setting takes the place of the whole of it, so the part of every file is off where the override stands.
func TestPartsOfOneSettingBothHold(t *testing.T) {
	bin, home := stylelint(t)
	program := filepath.Join(t.TempDir(), "plugin.exe")
	compile := exec.Command("go", "build", "-o", program, ".")
	compile.Dir = ".."
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("go build of the plugin: %v\n%s", err, out)
	}
	part := func(name, value string, files ...string) wire.BuildEntry {
		return wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "declaration-property-value-disallowed-list:" + name, Target: "source",
			Severity: wire.SeverityError, Rules: []string{"r." + name}, Value: wire.Value(value)}, Files: append([]string{}, files...), Exempt: []string{}}
	}
	var request struct{ Body wire.BuildRequest }
	read(t, filepath.Join("..", "4.0.1", "testdata", "cases", "31-build", "request.json"), &request)
	request.Body.Packages = []wire.BuildPackage{{Tags: []string{}, Entries: []wire.BuildEntry{
		part("a", `{"float":["left"]}`), part("b", `{"color":["red"]}`, "theme/**")}}}
	request.Body.LeftOut = []wire.RuleLeftOut{{Rule: "r.b", Folders: []string{"theme/old"}}}
	var built wire.BuildResponse
	ask(t, program, "build", request.Body, &built)
	dir := t.TempDir()
	// the project's own config takes build's line, so the globs are read against the project
	line := built.Lines[0]
	write(t, filepath.Join(dir, ".gragas", "presets", "stylelint", built.Files[0].Path), built.Files[0].Text)
	write(t, filepath.Join(dir, line.File), `{"extends":["`+line.Target+`"]}`)
	for _, c := range []struct {
		file string
		a, b bool
	}{{"a.css", true, false}, {"theme/a.css", true, true}, {"theme/old/a.css", true, false}} {
		write(t, filepath.Join(dir, c.file), "a { float: left; color: red; }\n")
		_, _, out := run(t, dir, home, "node", bin, c.file)
		if got := strings.Contains(out, "r.a/a"); got != c.a {
			t.Errorf("%s: the first part reports %v, want %v:\n%s", c.file, got, c.a, out)
		}
		if got := strings.Contains(out, "r.b/b"); got != c.b {
			t.Errorf("%s: the second part reports %v, want %v:\n%s", c.file, got, c.b, out)
		}
	}
}
