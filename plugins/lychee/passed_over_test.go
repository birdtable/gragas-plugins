package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestPassedOver holds what takes a link or a file out of a run unseen. Risk: the run reads clean over a link lychee
// answered from its cache, or over a file it did not read.
func TestPassedOver(t *testing.T) {
	config := []wire.Config{{Path: "shared.lychee.toml", Data: &wire.Bytes{Data: []byte("cache = true\n")}}}
	if _, err := readConfig(config); err == nil || !strings.Contains(err.Error(), "cache = true is refused") {
		t.Errorf("cache = true: %v", err)
	}
	cache := []wire.Result{{Kind: wire.KindRead, Files: []wire.File{{Path: cacheName, Data: wire.Bytes{Data: []byte("x,200,1\n")}}}}}
	if why := ignoring(cache); !strings.Contains(why, cacheName) {
		t.Errorf("a cache file: %q", why)
	}
	for stderr, passed := range map[string]bool{
		"  [WARN] Skipping file with invalid UTF-8 content: a.md\n": true,
		"  [WARN] docs/a.md: it was not read\n":                     true,
		"  [WARN] docs\\a.md: it was not read\n":                    true,
		"  [WARN] something about no file of the run\n":             false,
		"  [INFO] docs/a.md\n":                                      false,
		"":                                                          false,
	} {
		if why := passedOver(stderr, []string{"docs/a.md"}); (why != "") != passed {
			t.Errorf("%q: %q", stderr, why)
		}
	}
}
