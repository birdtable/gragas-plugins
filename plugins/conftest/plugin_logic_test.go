package main

import (
	"reflect"
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

func TestRegoRulesReadsThePackageAndTheHeadsInFileOrder(t *testing.T) {
	text := "package main.docker # the policy\n\n" +
		"default deny := false\n" +
		"deny[msg] {\n  msg := \"x\"\n}\n" +
		"warn_latest contains msg if {\n  msg := \"y\"\n}\n" +
		"violation_x := true\n" +
		"deny_fn(a) := a\n" +
		"  deny[inner] {\n"
	pkg, rules := regoRules(text)
	if pkg != "main.docker" {
		t.Errorf("package %q, want main.docker", pkg)
	}
	want := []rule{
		{"deny", wire.SeverityError},
		{"warn_latest", wire.SeverityWarning},
		{"violation_x", wire.SeverityError},
	}
	if !reflect.DeepEqual(rules, want) {
		t.Errorf("rules %+v, want %+v", rules, want)
	}
}

func TestAPolicyWithNoPackageOrHeadHasNone(t *testing.T) {
	pkg, rules := regoRules("# nothing\nallow := true\r\n")
	if pkg != "" || len(rules) != 0 {
		t.Errorf("got %q and %+v, want none", pkg, rules)
	}
}

func TestOnlyTheFirstPackageLineCounts(t *testing.T) {
	pkg, _ := regoRules("package a\npackage b\n")
	if pkg != "a" {
		t.Errorf("package %q, want a", pkg)
	}
}
