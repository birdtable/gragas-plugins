package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
)

// TestCompareAnswersALargeFileByteForByte holds the answer to a compare of a long project file, all depguard rows, to
// its digest. The request and the digest are of the module before compare's work on a row was made once.
func TestCompareAnswersALargeFileByteForByte(t *testing.T) {
	var own strings.Builder
	own.WriteString("linters:\n  settings:\n    depguard:\n      rules:\n        widgets:\n          deny:\n")
	for i := 0; own.Len() < 360<<10; i++ {
		fmt.Fprintf(&own, "            - pkg: example.test/widget/part%05d\n              desc: a made-up part, take the sprocket instead\n", i)
	}
	type object = map[string]any
	held := func(path, text string) object { return object{"path": path, "data": object{"text": text}} }
	in, err := json.Marshal(object{"contract": 4, "features": []string{}, "op": "compare", "body": object{
		"tool_version": "2.15.0",
		"packages": []object{{"folder": "", "tags": []string{}, "entries": []object{{
			"key": "errcheck", "target": "source", "severity": "error", "trial": false,
			"rules": []string{"go.err.1"}, "files": []string{}, "exempt": []string{},
		}}}},
		"built":   []object{held(".gragas/presets/golangci-lint/.golangci.yml", `{"linters":{"enable":["errcheck"]}}`)},
		"own":     []object{held(".golangci.yml", own.String())},
		"results": []any{},
	}})
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := plugin.ServeIO(bytes.NewReader(in), &out, newTest(t)); code != 0 {
		t.Fatalf("exit %d: %.300s", code, out.String())
	}
	const want = "ad38d7742d7e6deea7230e6953b65db6458b7f2a4b8ef76280018585dd31157b"
	if got := fmt.Sprintf("%x", sha256.Sum256(out.Bytes())); got != want {
		t.Errorf("the answer of %d bytes has the digest %s, want %s: %.600s", out.Len(), got, want, out.String())
	}
}
