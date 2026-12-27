package main

import (
	"strings"
	"testing"
)

// TestTheFindingPatternIsTheAdapters: the lines Findings takes as read are the lines the SDK reads.
func TestTheFindingPatternIsTheAdapters(t *testing.T) {
	if !strings.Contains(string(adapter), "pattern: '"+finding.String()+"'\n") {
		t.Errorf("adapter.yaml does not hold the pattern %s", finding)
	}
}

// TestADiagnosticWithNoFileFailsTheRunThoughOthersNameOne holds that a diagnostic with no position, which is tsc's own
// failure, is not left out beside one that names a file.
func TestADiagnosticWithNoFileFailsTheRunThoughOthersNameOne(t *testing.T) {
	out := string(answer(t, []byte(`{"contract":4,"features":[],"op":"findings","body":{"tool_version":"6.0.3","config":[],`+
		`"fixtures":["none"],"scratch":"/s","have":[{"round":0,"step":0,"kind":"run","exit":2,"cut":false,"files":[],"stderr":{"text":""},`+
		`"stdout":{"text":"src/a.ts(1,1): error TS2322: no\r\nerror TS2688: Cannot find type definition file for 'x' in /s/fixtures/tsconfig.json.\r\n"}}]}}`)))
	if !strings.Contains(out, `"ran":false`) || !strings.Contains(out, "error TS2688: Cannot find type definition file") || strings.Contains(out, "TS2322") ||
		!strings.Contains(out, "in fixtures/tsconfig.json.") || strings.Contains(out, "/s/fixtures") {
		t.Errorf("answered %s", out)
	}
}

// TestARunWhoseBuiltFileIsNotThereDidNotRun holds what tsc 6.0.3 printed for a project that extends the built file
// where no file is: the diagnostic has no position, so the run failed, though the source's own finding stands beside it.
func TestARunWhoseBuiltFileIsNotThereDidNotRun(t *testing.T) {
	out := string(answer(t, []byte(`{"contract":4,"features":[],"op":"findings","body":{"tool_version":"6.0.3","config":[],`+
		`"fixtures":[],"scratch":"/s","have":[{"round":0,"step":0,"kind":"run","exit":2,"cut":false,"files":[],"stderr":{"text":""},`+
		`"stdout":{"text":"error TS5083: Cannot read file '/p/.gragas/presets/tsc/tsconfig.json'.\nsrc/a.ts(1,14): error TS2322: Type 'string' is not assignable to type 'number'.\n"}}]}}`)))
	if !strings.Contains(out, `"ran":false`) || !strings.Contains(out, "error TS5083: Cannot read file") {
		t.Errorf("answered %s", out)
	}
}
