package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// TestAWrongSumIsNotPlaced: the tool a plugin's tests run is placed by the sha256 of its archive and of its
// program, so a row with either wrong is red and places nothing. It fetches the real release, so it runs on
// CI alone.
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
	at := strings.Index(pins, "- id: ast-grep\n")
	if at < 0 {
		t.Fatal("tools.yaml has no ast-grep row")
	}
	for name, key := range map[string]string{"the control": "", "a wrong archive sum": "archive", "a wrong program sum": "sha256"} {
		rows := pins
		if key != "" {
			// Every platform's, so the plant holds on whichever system runs it.
			sum := regexp.MustCompile(`(` + key + `: )[0-9a-f]{64}`)
			rows = pins[:at] + sum.ReplaceAllString(pins[at:], "${1}"+strings.Repeat("0", 64))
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
		err := placeForTests(root, "ast-grep")
		placed, globErr := filepath.Glob(filepath.Join(root, ".tools", "bin", "ast-grep*"))
		if globErr != nil {
			t.Fatal(globErr)
		}
		if key == "" && (err != nil || len(placed) == 0) {
			t.Fatalf("%s: got %v %v, want the program placed", name, err, placed)
		}
		if key != "" && (err == nil || len(placed) != 0) {
			t.Errorf("%s: got %v %v, want a refusal and nothing placed", name, err, placed)
		}
	}
}
