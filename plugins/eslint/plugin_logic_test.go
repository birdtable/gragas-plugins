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

func TestAConfigThatImportsAFileBesideItIsRefused(t *testing.T) {
	for _, text := range []string{
		`import base from "./base.js"`,
		`export * from '../shared.js'`,
		`const b = require("/abs/base.js")`,
		`const b = await import("./b.js")`,
	} {
		err := refuseReachingConfig([]wire.Config{cfg("eslint.config.js", text)})
		if msg := refusal(t, err, "/config/0/data/text"); !strings.Contains(msg, "reaches beyond its one file") {
			t.Errorf("%s: refused as %q", text, msg)
		}
	}
}

func TestAConfigThatImportsOnlyPackagesIsLetThrough(t *testing.T) {
	text := `import js from "@eslint/js"; const g = require("globals"); export default [js.configs.recommended];`
	if err := refuseReachingConfig([]wire.Config{cfg("eslint.config.js", text)}); err != nil {
		t.Fatal(err)
	}
}

func TestALegacyEslintrcIsRefusedAtItsPath(t *testing.T) {
	err := refuseUnsafeConfig([]wire.Config{cfg("eslint.config.js", ""), cfg("sub/.eslintrc.json", "{}")})
	refusal(t, err, "/config/1/path")
	if err := refuseUnsafeConfig([]wire.Config{cfg("eslint.config.js", "")}); err != nil {
		t.Fatal(err)
	}
}
