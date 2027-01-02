package main

import (
	"fmt"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestCommentsThatSwitchARuleOff(t *testing.T) {
	const src = `// biome-ignore lint/complexity/noExcessiveCognitiveComplexity: one
// a note between

function f() {}
/* biome-ignore lint: every rule */
g()
{/* biome-ignore-start lint/complexity: a group */}
h()
{/* biome-ignore-end lint/complexity: a group */}
// biome-ignore format: not the linter's
// biome-ignore-all lint/suspicious/noDebugger: the rest
/** biome-ignore lint/suspicious/noDebugger: in a doc comment */
i()
// biome-ignore lint/suspicious/noDebugger lint/style: a rule and a group
j()
`
	out, err := Biome{}.Comments(wire.CommentsRequest{Files: []wire.File{
		{Path: "a.ts", Data: wire.Bytes{Data: []byte(src)}},
		{Path: "a.md", Data: wire.Bytes{Data: []byte(src)}},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, c := range out.Comments {
		got = append(got, fmt.Sprintf("%s %d-%d %v", c.Path, c.Line, c.EndLine, c.Keys))
	}
	want(t, fmt.Sprint(got), "[a.ts 1-4 [complexity/noExcessiveCognitiveComplexity] a.ts 5-6 [] a.ts 7-9 [] a.ts 11-16 [suspicious/noDebugger] a.ts 12-13 [suspicious/noDebugger] a.ts 14-15 []]")
}
