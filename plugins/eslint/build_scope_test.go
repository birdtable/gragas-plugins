package main

import (
	"reflect"
	"testing"
)

// A folder's name is escaped where it becomes a glob and nowhere else.
func TestBuildGlobsEscapeTheFolder(t *testing.T) {
	at := scopeOf("web/app/[id]", packageEntry{Exempt: []string{"web/app/[id]/x.ts", "other/y.ts"}}, "")
	want := scope{within: [][]string{{`web/app/\[id\]/**`}}, exempt: []string{"web/app/[id]/x.ts", "other/y.ts"}}
	if !reflect.DeepEqual(at, want) {
		t.Errorf("a package below the root: %+v", at)
	}
	if got := unglobbed(globbed("app/[id]") + "/**"); got != "app/[id]" {
		t.Errorf("the folder of a glob: %q", got)
	}
}
