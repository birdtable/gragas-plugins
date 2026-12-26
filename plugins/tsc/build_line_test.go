package main

import (
	"path"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestTheLineBuildAsksForIsTaken: a project that has added it is read and run; any other path that starts with a dot
// is still refused in a run.
func TestTheLineBuildAsksForIsTaken(t *testing.T) {
	t.Parallel()
	extending := func(folder, to string) wire.Config {
		text := `{"extends":"` + to + `"}`
		return wire.Config{Path: path.Join(folder, "tsconfig.json"), Data: &wire.Bytes{Data: []byte(text)}}
	}
	for _, folder := range []string{"", "apps/web"} {
		c := extending(folder, targetFrom(folder))
		if err := refuseReachingConfig([]wire.Config{c}); err != nil {
			t.Errorf("%q: a run: %v", folder, err)
		}
		built := path.Join(presetsDir, folder, builtName)
		steps, err := closure(c, 0, nil)
		if err != nil || len(steps) == 0 || steps[0].Read.Glob != built {
			t.Errorf("%q: a config read = %+v, %v, want a read of %s", folder, steps, err, built)
		}
		have := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: built, Data: wire.Bytes{Data: []byte("{}")}}}}}
		if steps, err := closure(c, 1, have); err != nil || len(steps) > 0 {
			t.Errorf("%q: a config read with the file = %+v, %v", folder, steps, err)
		}
	}
	for folder, to := range map[string]string{
		"":         "./.gragas/presets/other/tsconfig.json",
		"apps/web": "./.gragas/presets/tsc/tsconfig.json",
	} {
		if err := refuseReachingConfig([]wire.Config{extending(folder, to)}); err == nil {
			t.Errorf("%q: %s is taken in a run", folder, to)
		}
	}
}

// TestAProjectThatTookTheLineIsCompared: compare judges what tsc prints, whatever the file extends.
func TestAProjectThatTookTheLineIsCompared(t *testing.T) {
	t.Parallel()
	exit := 0
	got, err := Tsc{}.Compare(wire.CompareRequest{
		Own:      []wire.File{{Path: "tsconfig.json", Data: wire.Bytes{Data: []byte(`{"extends":"` + targetFrom("") + `"}`)}}},
		Packages: []wire.BuildPackage{{Entries: []wire.BuildEntry{{PresetEntry: wire.PresetEntry{Key: "strict", Value: wire.Value("true"), Rules: []string{"a"}}}}}},
		Results:  []wire.Result{{Kind: wire.KindRun, Exit: &exit, Stdout: &wire.Bytes{Data: []byte(`{"compilerOptions":{"strict":true}}`)}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Unread) > 0 || len(got.Lines) != 1 || got.Lines[0].Verdict != wire.VerdictCovered {
		t.Errorf("compare = %+v, want one covered line", got)
	}
}
