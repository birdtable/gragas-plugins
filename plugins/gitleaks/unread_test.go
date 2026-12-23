package main

import (
	"maps"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestUnreadBelowAFolderFixtureIsNamed(t *testing.T) {
	run := &wire.Result{Stderr: &wire.Bytes{Data: []byte("1:00AM DBG skipping binary file mime_type=application/x-executable path=/s/src/tool\n")}}
	got := unread(run, []string{"src"}, "/s")
	if want := map[string]string{"src/tool": binary}; !maps.Equal(got, want) {
		t.Fatalf("unread = %v, want %v", got, want)
	}
}

func TestASkippedFileThatIsNeitherAFixtureNorAConfigIsNamed(t *testing.T) {
	run := &wire.Result{Stderr: &wire.Bytes{Data: []byte("1:00AM DBG skipping file: global allowlist path=/s/.gitleaks.toml\n1:00AM DBG skipping file: global allowlist path=/s/other.svg\n")}}
	got := unread(run, []string{"a.txt"}, "/s", ".gitleaks.toml", "")
	if want := map[string]string{"other.svg": byPath}; !maps.Equal(got, want) {
		t.Fatalf("unread = %v, want %v", got, want)
	}
}
