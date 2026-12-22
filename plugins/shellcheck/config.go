package main

import (
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The config the plan places when the project names none, so the run always names its config and ShellCheck never
// looks up the folders above for a .shellcheckrc.
const (
	defaultName = ".shellcheckrc"
	defaultText = "# Placed by the plugin: the project names no shellcheck config, so the run reads shellcheck's default checks.\n"
)

// ShellCheck reads shellcheck.* keys of .editorconfig files above each script whatever config the run names, so the
// plan places one that ends that search at the scratch folder.
const (
	editorName = ".editorconfig"
	editorText = "root = true\n"
)

// uppercase is the one optional check with no code of its own: it makes SC2154, which is on without it, report
// upper-case names too. So it is an entry by its name.
const uppercase = "check-unassigned-uppercase"

// optional are the checks of `shellcheck --list-optional` that raise codes nothing else raises, by name.
var optional = []struct {
	name  string
	codes []code
}{
	{"add-default-case", []code{{2249, wire.SeverityInfo}}},
	{"avoid-negated-conditions", []code{{2335, wire.SeverityInfo}}},
	{"avoid-nullary-conditions", []code{{2243, wire.SeverityInfo}, {2244, wire.SeverityInfo}}},
	{"check-extra-masked-returns", []code{{2312, wire.SeverityInfo}}},
	{"check-set-e-suppressed", []code{{2310, wire.SeverityInfo}, {2311, wire.SeverityInfo}}},
	{"deprecate-which", []code{{2230, wire.SeverityInfo}}},
	{"quote-safe-variables", []code{{2248, wire.SeverityInfo}}},
	{"require-double-brackets", []code{{2292, wire.SeverityInfo}}},
	{"require-double-equals", []code{{2338, wire.SeverityInfo}}},
	{"require-variable-braces", []code{{2250, wire.SeverityInfo}}},
	{"useless-use-of-cat", []code{{2002, wire.SeverityInfo}}},
}

// code is one of ShellCheck's codes and the severity of its level.
type code struct {
	n        int
	severity wire.Severity
}

func (c code) key() string { return "SC" + strconv.Itoa(c.n) }

// defaultCodes are the codes that are on with no config. ShellCheck's style level is info.
var defaultCodes = func() []code {
	var out []code
	for _, list := range []struct {
		codes    string
		severity wire.Severity
	}{{errorCodes, wire.SeverityError}, {warningCodes, wire.SeverityWarning}, {infoCodes, wire.SeverityInfo}, {styleCodes, wire.SeverityInfo}} {
		for _, f := range strings.Fields(list.codes) {
			n, err := strconv.Atoi(f)
			if err != nil {
				panic(err)
			}
			out = append(out, code{n, list.severity})
		}
	}
	return out
}()

// span is a range of codes a disable names, to excluded, as ShellCheck reads it.
type span struct{ from, to int }

// settings is what the plugin reads of a shellcheck config. name is its path in the scratch folder; text is placed
// there when the project named none.
type settings struct {
	name, text string
	disabled   []span
	enabled    map[string]bool
}

func (s settings) off(n int) bool {
	return slices.ContainsFunc(s.disabled, func(d span) bool { return n >= d.from && n < d.to })
}

func (s settings) enables(check string) bool { return s.enabled["all"] || s.enabled[check] }

func knownCheck(name string) bool {
	if name == "all" || name == uppercase {
		return true
	}
	for _, o := range optional {
		if o.name == name {
			return true
		}
	}
	return false
}

// directives are the key=value pairs of one line of a config: a value may be quoted, and a # ends the line.
func directives(line string) ([][2]string, error) {
	var out [][2]string
	for rest := strings.TrimLeft(line, " \t\r"); rest != "" && rest[0] != '#'; rest = strings.TrimLeft(rest, " \t\r") {
		key, after, ok := strings.Cut(rest, "=")
		if !ok || key == "" || strings.ContainsAny(key, " \t#") {
			return nil, fmt.Errorf("%q is no key=value pair", rest)
		}
		// ShellCheck ends the value of these three at a space or a line feed alone, so a tab or a CR is part of it.
		spaceOnly := key == "shell" || key == "source" || key == "source-path"
		ends := " \t\r"
		if spaceOnly {
			ends = " "
		}
		var value string
		if after != "" && (after[0] == '"' || after[0] == '\'') {
			end := strings.IndexByte(after[1:], after[0])
			if end < 0 {
				return nil, fmt.Errorf("the value of %s has no closing quote", key)
			}
			value, rest = after[1:end+1], after[end+2:]
		} else if end := strings.IndexAny(after, ends); end >= 0 {
			value, rest = after[:end], after[end:]
		} else {
			value, rest = after, ""
		}
		if spaceOnly && strings.ContainsAny(value, "\t\r") {
			return nil, fmt.Errorf("the value of %s holds a tab or CR, which shellcheck reads as part of it", key)
		}
		out = append(out, [2]string{key, value})
	}
	return out, nil
}

// disable reads the value of a disable directive: codes, ranges of codes, or all, parted by commas.
func disable(value string) ([]span, error) {
	var out []span
	// Digits alone: a sign is no part of a code.
	number := func(s string) (int, error) {
		n, err := strconv.ParseUint(strings.TrimPrefix(s, "SC"), 10, 31)
		return int(n), err
	}
	for _, item := range strings.Split(value, ",") {
		if item == "all" {
			out = append(out, span{0, 1000000})
			continue
		}
		first, last, ranged := strings.Cut(item, "-")
		from, err := number(first)
		to := from + 1
		if err == nil && ranged {
			to, err = number(last)
		}
		if err != nil {
			return nil, fmt.Errorf("disable names %q, which is no code, range or all", item)
		}
		out = append(out, span{from, to})
	}
	return out, nil
}

// readConfig finds the config of the request and reads it. ShellCheck reads one. A directive that would make the run
// check less than the entries say, or read files that are not placed, is refused.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{name: defaultName, text: defaultText, enabled: map[string]bool{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return settings{}, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return settings{}, plugin.Refusedf("/config/1/path", "shellcheck reads one config, and %s is a second beside %s", config[1].Path, config[0].Path)
	}
	c := config[0]
	switch {
	case strings.EqualFold(path.Base(c.Path), editorName):
		return settings{}, plugin.Refusedf("/config/0/path", "the plugin serves a .shellcheckrc, and %s is not one", c.Path)
	case c.Data == nil:
		return settings{}, plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), so the plugin cannot read it", c.Path)
	}
	for i, line := range strings.Split(c.Data.Text(), "\n") {
		refuse := func(format string, args ...any) (settings, error) {
			return settings{}, plugin.Refusedf("/config/0/data", "%s line %d: %s", c.Path, i+1, fmt.Sprintf(format, args...))
		}
		pairs, err := directives(line)
		if err != nil {
			return refuse("%v", err)
		}
		for _, p := range pairs {
			key, value := p[0], p[1]
			switch key {
			case "disable":
				spans, err := disable(value)
				if err != nil {
					return refuse("%v", err)
				}
				s.disabled = append(s.disabled, spans...)
			case "enable":
				for _, name := range strings.Split(value, ",") {
					if !knownCheck(name) {
						return refuse("%q is no optional check of shellcheck 0.12.0", name)
					}
					s.enabled[name] = true
				}
			case "shell", "source", "source-path":
				if value == "" {
					return refuse("%s has no value", key)
				}
			case "external-sources":
				if value != "false" {
					return refuse("external-sources would have shellcheck read files that are not placed for the run")
				}
			case "extended-analysis":
				if value != "true" && value != "full" {
					return refuse("extended-analysis=%s makes the run check less than the entries say", value)
				}
			default:
				return refuse("%q is no directive the plugin reads", key)
			}
		}
	}
	s.name, s.text = c.Path, ""
	return s, nil
}
