package main

import (
	"reflect"
	"testing"
)

// The globs of a placed file count from the config's folder, and a folder's name is escaped there and nowhere else.
func TestBuildGlobsCountFromTheConfigsFolder(t *testing.T) {
	at, ok := scopeOf("web", "web/app/[id]", packageEntry{Exempt: []string{"web/app/[id]/x.ts", "other/y.ts"}}, "")
	want := scope{within: [][]string{{`app/\[id\]/**`}}, exempt: []string{"app/[id]/x.ts"}}
	if !ok || !reflect.DeepEqual(at, want) {
		t.Errorf("a package below the config: %v %+v", ok, at)
	}
	if _, ok := scopeOf("web", "sdk", packageEntry{}, ""); ok {
		t.Error("a package outside the config's folder holds in nothing it reads")
	}
	if got := unglobbed(globbed("app/[id]") + "/**"); got != "app/[id]" {
		t.Errorf("the folder of a glob: %q", got)
	}
}
