package main

import (
	"strings"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func cfg(path, text string) wire.Config {
	return wire.Config{Path: path, Data: &wire.Bytes{Data: []byte(text)}}
}

func TestNoConfigIsTheDefaultTheRunNamesItself(t *testing.T) {
	s, err := readConfig(nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.name != defaultName || s.text != defaultText || !s.useDefault {
		t.Fatalf("got %+v, want the default config placed", s)
	}
}

func TestAConfigIsReadForItsExtendAndRules(t *testing.T) {
	text := "[extend]\nuseDefault = true\ndisabledRules = [\"aws-access-token\"]\n\n[[rules]]\nid = \"mine\"\nregex = '''x'''\n\n[[rules]]\nid = \"helper\"\nskipReport = true\nregex = '''y'''\n"
	s, err := readConfig([]wire.Config{cfg("conf/.gitleaks.toml", text)})
	if err != nil {
		t.Fatal(err)
	}
	if s.name != "conf/.gitleaks.toml" || !s.useDefault || !s.disabled["aws-access-token"] {
		t.Errorf("got %+v", s)
	}
	if len(s.rules) != 2 || s.rules[0].id != "mine" || s.rules[0].skip || s.rules[1].id != "helper" || !s.rules[1].skip {
		t.Errorf("rules %+v", s.rules)
	}
}

func TestAConfigTheToolWouldReadDifferentlyIsRefused(t *testing.T) {
	cases := []struct {
		name, says string
		files      []wire.Config
	}{
		{"an ignore file", "ignore file", []wire.Config{cfg(".gitleaksignore", "")}},
		{"not TOML by name", "not one", []wire.Config{cfg("g.yaml", "a: 1")}},
		{"a second config", "a second", []wire.Config{cfg("a.toml", ""), cfg("b.toml", "")}},
		{"not TOML in the file", "not TOML", []wire.Config{cfg("a.toml", "= =")}},
		{"an extend path", "extend", []wire.Config{cfg("a.toml", "[extend]\npath = \"base.toml\"\n")}},
	}
	for _, c := range cases {
		_, err := readConfig(c.files)
		we, ok := err.(*wire.Error)
		if !ok || we.Code != wire.CodeRefused || !strings.Contains(we.Message, c.says) {
			t.Errorf("%s: got %v, want a refusal saying %q", c.name, err, c.says)
		}
	}
}
