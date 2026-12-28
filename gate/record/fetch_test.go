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
	t.Setenv("HATCH_BREAK", "1")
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
	// What hatch says of an archive and of a program off its pin. The program is the archive's own member, .exe on windows.
	who := map[string]string{"archive": "the archive", "sha256": regexp.QuoteMeta(tool) + `(\.exe)?`}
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
			said := regexp.MustCompile(`refused https://[^ ]+: ` + who[key] + ` has sha256 ([0-9a-f]{64}), and the pin is ([0-9a-f]{64})`).FindStringSubmatch(out)
			if said == nil || said[2] != firstDigitOff(said[1]) {
				t.Errorf("%s: red, but not with hatch's refusal of a sum one digit off its pin: %s", name, out)
			}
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
