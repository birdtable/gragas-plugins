package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func cfg(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func refusal(t *testing.T, err error, at string) string {
	t.Helper()
	we, ok := err.(*wire.Error)
	if !ok || we.Code != wire.CodeRefused || we.Path != at {
		t.Fatalf("got %v, want a refusal at %s", err, at)
	}
	return we.Message
}

func TestAConfigThatReachesBeyondItsFileIsRefused(t *testing.T) {
	cases := []struct{ name, text, says string }{
		{"a relative extends", `{"extends":"./base.json"}`, "extends"},
		{"an extends in a list", `{"extends":["@tsconfig/node20/tsconfig.json","../base.json"]}`, "extends"},
		{"references", `{"references":[{"path":"../b"}]}`, "references"},
		{"a compiler plugin", `{"compilerOptions":{"plugins":[{"name":"x"}]}}`, "compiler plugins"},
	}
	for _, c := range cases {
		err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", c.text)})
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, c.says) {
			t.Errorf("%s: refused as %q, want it to say %q", c.name, msg, c.says)
		}
	}
}

func TestAConfigOfOneFileIsLetThrough(t *testing.T) {
	for _, text := range []string{`{}`, `{"extends":"@tsconfig/node20/tsconfig.json"}`, `{"references":null}`, `not json`} {
		if err := refuseReachingConfig([]wire.Config{cfg("tsconfig.json", text)}); err != nil {
			t.Errorf("%s: %v", text, err)
		}
	}
}

func TestAConfigThatIsNotJSONIsRefusedAtItsPath(t *testing.T) {
	err := refuseUnsafeConfig([]wire.Config{cfg("tsconfig.json", "{}"), cfg("tsconfig.yaml", "a: 1")})
	refusal(t, err, "/config/1/path")
	if err := refuseUnsafeConfig([]wire.Config{cfg("tsconfig.json", "{}")}); err != nil {
		t.Fatal(err)
	}
}
