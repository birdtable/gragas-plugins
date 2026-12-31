package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// callMemory is what one call of a module may hold.
const callMemory = 256 << 20

// TestTenFoldersStayUnderTheCallsMemory: the read and the compare of ten folders, with prints of a real one's size,
// stay under what a call may hold in a run of main, which leaves the collector off until the memory held comes near
// memoryLimit. Each runs in a process of its own, since the heap's high mark and the collector's setting are the whole
// process's. The ceiling alone does not see main's two lines go, since Go's own setting holds less, so the setting main
// leaves behind is asked too.
func TestTenFoldersStayUnderTheCallsMemory(t *testing.T) {
	if call := os.Getenv("ESLINT_MEASURED_CALL"); call != "" {
		measuredCall(t, call)
		return
	}
	for _, call := range []string{"entries", "compare"} {
		cmd := exec.CommandContext(t.Context(), os.Args[0], "-test.run=^TestTenFoldersStayUnderTheCallsMemory$", "-test.v")
		cmd.Env = append(os.Environ(), "ESLINT_MEASURED_CALL="+call)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", call, err, out)
		}
		_, after, found := strings.Cut(string(out), "heap=")
		figure, _, _ := strings.Cut(after, "\n")
		held, err := strconv.ParseUint(figure, 10, 64)
		if !found || err != nil {
			t.Fatalf("%s: no heap figure in\n%s", call, out)
		}
		t.Logf("%s: %d MiB", call, held>>20)
		if held >= callMemory {
			t.Errorf("%s: the heap rose to %d MiB, and a call may hold %d", call, held>>20, callMemory>>20)
		}
	}
}

// measuredCall hands main one call over ten folders of a case's entries and prints the heap's high mark.
func measuredCall(t *testing.T, call string) {
	t.Helper()
	var body struct {
		Body wire.BuildRequest `json:"body"`
	}
	if err := json.Unmarshal(caseRequest(t, "29-preset-bans-lists-and-plugins"), &body); err != nil {
		t.Fatal(err)
	}
	one := body.Body.Packages[0]
	var packages []packageEntries
	for i := range 10 {
		p := one
		p.Folder = fmt.Sprintf("packages/p%d", i)
		packages = append(packages, p)
	}
	built := builtOf(t, "", packages...)
	config := "import preset from \"" + builtTarget + "\";\n\nexport default [...preset];\n"
	results := planned(t, builtPath, config, built, madePrint(one.Entries))
	var request any
	switch call {
	case "entries":
		request = wire.EntriesRequest{Gathered: wire.Gathered{ToolVersion: "10.16.0",
			Config: []wire.Config{{Path: "eslint.config.mjs", Data: &wire.Bytes{Data: []byte(built)}}}, Have: results, Scratch: "/s"}, Target: "source"}
	case "compare":
		request = wire.CompareRequest{ToolVersion: "10.16.0", Packages: packages, Results: results,
			Built: []wire.File{{Path: builtRead, Data: wire.Bytes{Data: []byte(built)}}},
			Own:   []wire.File{{Path: builtPath, Data: wire.Bytes{Data: []byte(config)}}}}
	default:
		t.Fatalf("no such call: %s", call)
	}
	sent, err := json.Marshal(map[string]any{"op": call, "contract": 4, "features": []string{}, "body": request})
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "request.json"), sent, 0o600); err != nil {
		t.Fatal(err)
	}
	in, err := os.Open(filepath.Join(dir, "request.json"))
	if err != nil {
		t.Fatal(err)
	}
	out, err := os.Create(filepath.Join(dir, "response.json"))
	if err != nil {
		t.Fatal(err)
	}
	stdin, stdout := os.Stdin, os.Stdout
	runtime.GC()
	debug.FreeOSMemory()
	os.Stdin, os.Stdout = in, out
	main()
	os.Stdin, os.Stdout = stdin, stdout
	// Windows removes no folder that holds an open file.
	if err := errors.Join(in.Close(), out.Close()); err != nil {
		t.Fatal(err)
	}
	var m runtime.MemStats
	runtime.ReadMemStats(&m)
	fmt.Printf("heap=%d\n", m.HeapSys)
	if percent, limit := debug.SetGCPercent(100), debug.SetMemoryLimit(-1); percent != -1 || limit != memoryLimit {
		t.Errorf("main left the collector at %d%% with a limit of %d, not off up to %d", percent, limit, memoryLimit)
	}
	answered, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(answered, []byte(`{"ok":`)) {
		t.Fatalf("%s was not answered: %.200s", call, answered)
	}
}

// madePrint is a print as ESLint writes one, as planned takes it: the rules the entries name, 1000 more, and the
// globals, about 90 KiB.
func madePrint(entries []packageEntry) string {
	var rules, globals []string
	for _, e := range entries {
		if e.Value == nil {
			rules = append(rules, fmt.Sprintf("%q:[2]", e.Key))
		}
	}
	for i := range 1000 {
		rules = append(rules, fmt.Sprintf(`"other/rule-%d":[2,{"allow":[],"ignoreRestSiblings":false}]`, i))
	}
	for i := range 1200 {
		globals = append(globals, fmt.Sprintf(`"someGlobalName%d":false`, i))
	}
	return "{" + strings.Join(rules, ",") + `},"languageOptions":{"globals":{` + strings.Join(globals, ",") + "}}"
}
