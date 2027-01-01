package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A script without a list is what it was, and one with a list makes it in the run and ends with Conftest's own code.
func TestTheScriptsTwoForms(t *testing.T) {
	const flags = "conftest test --config-file .gragas/presets/conftest/c.toml --capabilities .gragas/presets/conftest/caps.json" +
		" --policy .gragas/presets/conftest/a.rego --parser= --combine --all-namespaces --show-builtin-errors --no-fail=false --ignore= --data= --update= -- \"$@\""
	head := "# made by us\nset -euf\nnames=$(git -c core.quotePath=false ls-files -- ':(glob)*.json')\n" + scriptHead
	for list, want := range map[string]string{
		"": head + "exec " + flags + "\n",
		pnpmLicences: head + `lists=$(mktemp -d) || exit 1
trap 'rm -rf "$lists"' EXIT
case $lists in /* | [A-Za-z]:/*) ;; *) echo 'conftest: the temporary folder is not named from the root: set TMPDIR to a full path' >&2; exit 1 ;; esac
[ ! -f pnpm-workspace.yaml ] || ! grep -q -E "^[\"']?(only|dev|production)[\"']?[[:space:]]*:" pnpm-workspace.yaml ||
	{ echo 'conftest: pnpm-workspace.yaml sets only, dev or production, which narrows the licence list: take it out' >&2; exit 1; }
export pnpm_config_ignore_pnpmfile=true pnpm_config_optional=true pnpm_config_dev=null pnpm_config_production=null
pnpm -r licenses list --json >"$lists/pnpm-licences.json" ||
	{ echo 'conftest: pnpm did not list the licences' >&2; exit 1; }
[ -s "$lists/pnpm-licences.json" ] || { echo 'conftest: pnpm listed nothing' >&2; exit 1; }
` + flags + ` "$lists/pnpm-licences.json"` + "\n",
	} {
		if got := script("made by us", []scripted{{name: "a", patterns: []string{"*.json"}, list: list}}); got != want {
			t.Errorf("list %q:\n%s\nwant\n%s", list, got, want)
		}
	}
}

// TestTheScriptMakesTheLicenceList runs the built script with stand-ins for pnpm and Conftest.
func TestTheScriptMakesTheLicenceList(t *testing.T) {
	t.Parallel()
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Fatal(err)
	}
	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	stub := t.TempDir()
	for name, text := range map[string]string{
		program: "#!/bin/sh\nfor n; do last=$n; done\necho \"<$last>\"\ncat \"$last\"\nexit \"$CONFTEST_ENDS\"\n",
		"pnpm":  "#!/bin/sh\necho \"asked: $* $pnpm_config_ignore_pnpmfile $pnpm_config_optional $pnpm_config_dev $pnpm_config_production\" >&2\nprintf '%s' \"$PNPM_SAYS\"\nexit \"$PNPM_ENDS\"\n",
	} {
		if err := os.WriteFile(filepath.Join(stub, name), []byte(text), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	for name, c := range map[string]struct {
		says, workspace      string
		pnpm, conftest, ends int
		why                  string
	}{
		"green":                      {says: `{"MIT":[]}`},
		"conftest's code":            {says: `{"MIT":[]}`, conftest: 3, ends: 3},
		"pnpm fails":                 {says: `{"MIT":[]}`, pnpm: 7, ends: 1, why: "did not list"},
		"pnpm says nothing":          {ends: 1, why: "listed nothing"},
		"only in the workspace file": {says: `{}`, workspace: "only: dev\n", ends: 1, why: "sets only"},
		"dev in the workspace file":  {says: `{}`, workspace: "dev: true\n", ends: 1, why: "sets only, dev or production"},
		"production, quoted":         {says: `{}`, workspace: "'production' : false\n", ends: 1, why: "sets only, dev or production"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			env := append(os.Environ(), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
				"PATH="+stub+string(os.PathListSeparator)+os.Getenv("PATH"), "PNPM_SAYS="+c.says,
				"PNPM_ENDS="+string(rune('0'+c.pnpm)), "CONFTEST_ENDS="+string(rune('0'+c.conftest)))
			files := map[string]string{
				"package.json": "{}\n",
				builtScript:    script("made by us", []scripted{{name: "a", patterns: []string{"package.json"}, list: pnpmLicences}}),
			}
			if c.workspace != "" {
				files["pnpm-workspace.yaml"] = c.workspace
			}
			for file, text := range files {
				if err := os.WriteFile(filepath.Join(dir, file), []byte(text), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for _, args := range [][]string{{"init", "--quiet"}, {"add", "package.json"}} {
				cmd := exec.Command(git, args...)
				cmd.Dir, cmd.Env = dir, env
				if out, err := cmd.CombinedOutput(); err != nil {
					t.Fatalf("git %q: %v\n%s", args, err, out)
				}
			}
			cmd := exec.Command(sh, builtScript)
			cmd.Dir, cmd.Env = dir, env
			out, _ := cmd.CombinedOutput()
			said, code := string(out), cmd.ProcessState.ExitCode()
			ran := strings.Contains(said, "pnpm-licences.json>")
			if code != c.ends || !strings.Contains(said, c.why) || ran != (c.why == "") {
				t.Fatalf("ended %d, want %d and %q:\n%s", code, c.ends, c.why, said)
			}
			if ran && (!strings.Contains(said, "asked: -r licenses list --json true true null null") || !strings.Contains(said, c.says)) {
				t.Errorf("the list: %s", said)
			}
			if !ran {
				return
			}
			// macOS's mktemp takes no TMPDIR, so the folder is read from what Conftest was handed.
			_, list, _ := strings.Cut(said, "<")
			list, _, _ = strings.Cut(list, ">")
			if _, err := os.Stat(filepath.Dir(list)); list == "" || !os.IsNotExist(err) {
				t.Errorf("the list's folder %q is left behind: %v", filepath.Dir(list), err)
			}
		})
	}
}

// The option holds one word, and the script makes a list where a built policy asks for one.
func TestBuildTakesTheListOption(t *testing.T) {
	const rego = "package gragas.licences\n\ndeny contains msg if {\n\tmsg := \"x\"\n}\n"
	entry := func(list string) wire.BuildEntry {
		e := ruled("licences", map[string]string{"rego": rego, "list": list}, "r")
		e.Files = []string{"**/package.json"}
		return e
	}
	res, err := buildOf(wire.BuildRequest{}, entry(pnpmLicences))
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(res.Files, func(f wire.BuiltFile) bool { return f.Path == builtScript })
	if at < 0 || !strings.Contains(res.Files[at].Text, "pnpm -r licenses list --json") {
		t.Errorf("the built files: %+v", res.Files)
	}
	_, err = buildOf(wire.BuildRequest{}, entry("npm-licences"))
	if e, ok := err.(*wire.Error); !ok || !strings.Contains(e.Message, `"pnpm-licences"`) {
		t.Errorf("another word: %v", err)
	}
}
