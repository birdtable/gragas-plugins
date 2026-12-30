package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAWrongSumIsNotPlaced: a release program is placed by the sha256 of its archive and of its program, so a row
// with either wrong is red in hatch's own words, which a network error is not, and places nothing. ast-grep is a
// zip, which a plugin's tests run, and zizmor a tar.gz (a zip on windows), which the workflows check runs. It
// fetches the real releases, so it runs on CI alone.
func TestAWrongSumIsNotPlaced(t *testing.T) {
	if os.Getenv("CI") != "true" {
		t.Skip("did not run: it fetches a release, so it runs on CI alone")
	}
	read := func(name string) string {
		b, err := os.ReadFile(filepath.Join("..", "..", filepath.FromSlash(name)))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	pins := read("tools.yaml")
	for _, tool := range []string{"ast-grep", "zizmor"} {
		t.Run(tool, func(t *testing.T) { aWrongSumIsNotPlaced(t, read, pins, tool) })
	}
}

func aWrongSumIsNotPlaced(t *testing.T, read func(string) string, pins, tool string) {
	at := strings.Index(pins, "- id: "+tool+"\n")
	if at < 0 {
		t.Fatalf("tools.yaml has no %s row", tool)
	}
	for name, key := range map[string]string{"the control": "", "a wrong archive sum": "archive", "a wrong program sum": "sha256"} {
		rows := pins
		if key != "" {
			// Every platform's, so the plant holds on whichever system runs it.
			sum := regexp.MustCompile(key + `: [0-9a-f]{64}`)
			rows = pins[:at] + sum.ReplaceAllStringFunc(pins[at:], func(pin string) string {
				digits := len(key + ": ")
				return pin[:digits] + firstDigitOff(pin[digits:])
			})
			if rows == pins {
				t.Fatalf("%s: nothing was planted", name)
			}
		}
		root := tree(t, map[string]string{
			"tools.yaml":         rows,
			"gate/ci-prepare.sh": read("gate/ci-prepare.sh"),
			"gate/read-pins.sh":  read("gate/read-pins.sh"),
			"gate/pins.conf":     read("gate/pins.conf"),
			"gate/hatch.sh":      read("gate/hatch.sh"),
			"gate/go-tool.sh":    read("gate/go-tool.sh"),
			"tools/hatch.mod":    read("tools/hatch.mod"),
			"tools/hatch.sum":    read("tools/hatch.sum"),
		})
		out, err := placeForTests(root, tool)
		placed, globErr := filepath.Glob(filepath.Join(root, ".tools", "bin", tool+"*"))
		if globErr != nil {
			t.Fatal(globErr)
		}
		if key == "" && (err != nil || len(placed) == 0) {
			t.Fatalf("%s: got %v %v, want the program placed", name, err, placed)
		}
		if key != "" && (err == nil || len(placed) != 0) {
			t.Errorf("%s: got %v %v, want a refusal and nothing placed", name, err, placed)
		}
		if key != "" {
			found, pin, ok := sumRefused(out, tool, key)
			if !ok || pin != firstDigitOff(found) {
				t.Errorf("%s: red, but not with hatch's refusal of a sum one digit off its pin: %s", name, out)
			}
		}
	}
}

// sumRefused reads hatch's refusal of a sum off its pin: the sum it found and the pin, each 64 hex digits, or not ok.
// key is the pin's name in the tool's row: archive, or sha256 for the program, the archive's own member, .exe on windows.
func sumRefused(out, tool, key string) (found, pin string, ok bool) {
	who := "the archive"
	if key == "sha256" {
		who = regexp.QuoteMeta(tool) + `(?:\.exe)?`
	}
	sentence := regexp.MustCompile(`refused https://[^ ]+: ` + who + ` has sha256 (?P<found>[0-9a-f]{64}), and the pin is (?P<pin>[0-9a-f]{64})\b`)
	said := sentence.FindStringSubmatch(out)
	if said == nil {
		return "", "", false
	}
	return said[sentence.SubexpIndex("found")], said[sentence.SubexpIndex("pin")], true
}

// TestHatchsRefusalOfASumIsRead: the sentences are hatch's own, the same in v0.33.0, as a run printed them on Linux and on Windows, so
// the reading is held on every system and with no download.
func TestHatchsRefusalOfASumIsRead(t *testing.T) {
	const (
		archive    = "hatch tools fetch: ast-grep: refused https://github.com/ast-grep/ast-grep/releases/download/0.51.0/app-x86_64-unknown-linux-gnu.zip: the archive has sha256 a7eead5552d3a8daad70f5d50d935da44bd0c138e946b5b0a96b1d38169fa639, and the pin is 07eead5552d3a8daad70f5d50d935da44bd0c138e946b5b0a96b1d38169fa639\n"
		program    = "hatch tools fetch: ast-grep: refused https://github.com/ast-grep/ast-grep/releases/download/0.51.0/app-x86_64-unknown-linux-gnu.zip: ast-grep has sha256 99b5aeab1f47536789482b4517595b759de910f7f1f1d1f80c752824e894e38e, and the pin is 09b5aeab1f47536789482b4517595b759de910f7f1f1d1f80c752824e894e38e\n"
		programExe = "hatch tools fetch: ast-grep: refused https://github.com/ast-grep/ast-grep/releases/download/0.51.0/app-x86_64-pc-windows-msvc.zip: ast-grep.exe has sha256 8ac5d5e90484e727c6ca53114c77c93b26e63a42bf9db07efda5008a5a4165a3, and the pin is 0ac5d5e90484e727c6ca53114c77c93b26e63a42bf9db07efda5008a5a4165a3\n"
		zizmor     = "hatch tools fetch: zizmor: refused https://github.com/zizmorcore/zizmor/releases/download/v1.32.0/zizmor-x86_64-pc-windows-msvc.zip: the archive has sha256 d284a16e09d9df4ce2c000357e7b59bd531be093bea5718a1ce225b449b59d49, and the pin is 0284a16e09d9df4ce2c000357e7b59bd531be093bea5718a1ce225b449b59d49\n"
		zizmorExe  = "hatch tools fetch: zizmor: refused https://github.com/zizmorcore/zizmor/releases/download/v1.32.0/zizmor-x86_64-pc-windows-msvc.zip: zizmor.exe has sha256 7e15e89277a8d051589476a6c3333067541dc469ddc59535545bd458d0fc6d82, and the pin is 0e15e89277a8d051589476a6c3333067541dc469ddc59535545bd458d0fc6d82\n"
	)
	for name, c := range map[string]struct{ out, tool, key, found, pin string }{
		"an archive":                    {archive, "ast-grep", "archive", "a7eead5552d3a8daad70f5d50d935da44bd0c138e946b5b0a96b1d38169fa639", "07eead5552d3a8daad70f5d50d935da44bd0c138e946b5b0a96b1d38169fa639"},
		"a program":                     {program, "ast-grep", "sha256", "99b5aeab1f47536789482b4517595b759de910f7f1f1d1f80c752824e894e38e", "09b5aeab1f47536789482b4517595b759de910f7f1f1d1f80c752824e894e38e"},
		"a program on windows":          {programExe, "ast-grep", "sha256", "8ac5d5e90484e727c6ca53114c77c93b26e63a42bf9db07efda5008a5a4165a3", "0ac5d5e90484e727c6ca53114c77c93b26e63a42bf9db07efda5008a5a4165a3"},
		"zizmor's archive":              {zizmor, "zizmor", "archive", "d284a16e09d9df4ce2c000357e7b59bd531be093bea5718a1ce225b449b59d49", "0284a16e09d9df4ce2c000357e7b59bd531be093bea5718a1ce225b449b59d49"},
		"zizmor's program on windows":   {zizmorExe, "zizmor", "sha256", "7e15e89277a8d051589476a6c3333067541dc469ddc59535545bd458d0fc6d82", "0e15e89277a8d051589476a6c3333067541dc469ddc59535545bd458d0fc6d82"},
		"another tool's program":        {program, "zizmor", "sha256", "", ""},
		"an archive, read as a program": {archive, "ast-grep", "sha256", "", ""},
		"a program, read as an archive": {program, "ast-grep", "archive", "", ""},
		"a found sum too short":         {strings.Replace(program, "has sha256 9", "has sha256 ", 1), "ast-grep", "sha256", "", ""},
		"a pin too short":               {strings.Replace(program, "the pin is 0", "the pin is ", 1), "ast-grep", "sha256", "", ""},
		"nothing printed":               {"", "ast-grep", "sha256", "", ""},
	} {
		found, pin, ok := sumRefused(c.out, c.tool, c.key)
		if found != c.found || pin != c.pin || ok != (c.found != "") {
			t.Errorf("%s: got %q, %q and %v, want %q and %q", name, found, pin, ok, c.found, c.pin)
		}
	}
}

// firstDigitOff is the sum with its first digit changed and the rest as it was, so a hatch that skips the first digit is caught.
func firstDigitOff(sum string) string {
	if sum[0] == '0' {
		return "1" + sum[1:]
	}
	return "0" + sum[1:]
}
