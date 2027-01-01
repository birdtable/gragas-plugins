package main

import (
	"slices"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// comparedInSvc is compare's answer for a project in svc, as gragas hands it: every path from the repository's root.
// names and texts of the own files alternate.
func comparedInSvc(t *testing.T, own ...string) wire.CompareResponse {
	t.Helper()
	files := []wire.File{}
	for i := 0; i < len(own); i += 2 {
		files = append(files, wire.File{Path: own[i], Data: wire.Bytes{Data: []byte(own[i+1])}})
	}
	entry := wire.BuildEntry{PresetEntry: wire.PresetEntry{Key: "MD001", Target: "source", Severity: wire.SeverityError, Rules: []string{"one"}}}
	got, err := Markdownlint{}.Compare(wire.CompareRequest{
		ToolVersion: "0.23.0",
		Packages:    []wire.BuildPackage{{Entries: []wire.BuildEntry{entry}}},
		Built:       []wire.File{{Path: "svc/" + builtPath, Data: wire.Bytes{Data: []byte(`{"default": false, "MD001": true}`)}}},
		Own:         files,
	})
	if err != nil {
		t.Fatal(err)
	}
	return got
}

// weakerIn holds that the one line of the answer is weaker and stands in file.
func weakerIn(t *testing.T, got wire.CompareResponse, file string) {
	t.Helper()
	if len(got.Lines) != 1 || got.Lines[0].Verdict != wire.VerdictWeaker || got.Lines[0].File != file {
		t.Errorf("lines %+v, unread %+v", got.Lines, got.Unread)
	}
}

const looser = `{"extends": "` + builtPath + `", "MD001": false}`

// TestCompareFindsTheConfigInAFolder: compare is handed paths from the repository's root, so the config of a project in
// a folder is the one markdownlint finds by its name there. Risk: none is found, and nothing is compared.
func TestCompareFindsTheConfigInAFolder(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"svc/.markdownlint.jsonc":      looser,
		"svc/.markdownlint-cli2.jsonc": `{"config": ` + looser + `}`,
	} {
		got := comparedInSvc(t, name, text)
		weakerIn(t, got, name)
		if len(got.Unread) != 0 {
			t.Errorf("%s: unread %+v", name, got.Unread)
		}
	}
}

// TestCompareKeepsTheTopConfigOutOfAFolder: a config at the repository's top is not the one of a project in a folder,
// and is a row of its own.
func TestCompareKeepsTheTopConfigOutOfAFolder(t *testing.T) {
	t.Parallel()
	got := comparedInSvc(t, ".markdownlint.jsonc", `{"MD001": true}`, "svc/.markdownlint.jsonc", looser)
	weakerIn(t, got, "svc/.markdownlint.jsonc")
	if len(got.Unread) != 1 || got.Unread[0].File != ".markdownlint.jsonc" {
		t.Errorf("unread %+v", got.Unread)
	}
}

// TestCompareFollowsExtendsToTheTop: a folder's config may extend the file at the repository's top, which has a name
// markdownlint finds by itself.
func TestCompareFollowsExtendsToTheTop(t *testing.T) {
	t.Parallel()
	got := comparedInSvc(t, ".markdownlint.jsonc", `{"MD001": false}`, "svc/.markdownlint.jsonc", `{"extends": "../.markdownlint.jsonc"}`)
	weakerIn(t, got, ".markdownlint.jsonc")
	if len(got.Unread) != 0 {
		t.Errorf("unread %+v", got.Unread)
	}
}

// TestCompareNamesTheFolderItLookedIn: where no config stands in the project's folder, the row says that folder.
func TestCompareNamesTheFolderItLookedIn(t *testing.T) {
	t.Parallel()
	got := comparedInSvc(t, ".markdownlint.jsonc", `{"MD001": false}`)
	if !slices.ContainsFunc(got.Unread, func(u wire.Unread) bool { return strings.Contains(u.Why, "stands in svc to extend it") }) {
		t.Errorf("unread %+v", got.Unread)
	}
}
