package main

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// configNames are the config names the plugin reads: those Vale 3.31 finds by itself, and the built file.
var configNames = []string{".vale.ini", "_vale.ini", "vale.ini", ".config/vale.ini", builtName}

// The plugin reads a config by an allowlist. Before any section it takes StylesPath, Vocab and MinAlertLevel, which
// cannot weaken the check: the run asks for every level. In its one section it takes BasedOnStyles and a line per
// rule. Every other key is refused: refusedKeys say why, and one in neither list is refused by name.
var refusedKeys = map[string]string{
	"BlockIgnores":      "it takes text out of the check",
	"TokenIgnores":      "it takes text out of the check",
	"IgnorePatterns":    "it takes text out of the check",
	"IgnoredScopes":     "it takes text out of the check",
	"SkippedScopes":     "it takes text out of the check",
	"IgnoredClasses":    "it takes text out of the check",
	"IgnoredPaths":      "it takes files out of the check",
	"CommentDelimiters": "it changes which comments turn rules off",
	"Transform":         "it runs an external program over the files",
	"View":              "it chooses which parts of a file the rules read",
	"Lang":              "it changes how the text is read",
	"WordTemplate":      "it changes what the rules match",
	"Grammars":          "it chooses parsers that change what the rules read",
	"Packages":          "it downloads styles the plugin has not read",
}

// sections are the section names the plugin takes, and the fixtures each matches.
var sections = map[string][]string{
	"*":               {".md", ".markdown", ".txt"},
	"*.md":            {".md"},
	"*.{md,markdown}": {".md", ".markdown"},
}

var (
	styleName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*$`)
	ruleKey   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]*\.[A-Za-z0-9][A-Za-z0-9_-]*$`)
)

// check is one rule's line in the config: off, on at its own level, or on at the level it names.
type check struct {
	on    bool
	level string
}

// settings is what the plugin reads of the project's config.
type settings struct {
	name string // the config's path, "" where there is none
	// styles is StylesPath as a path in the project, "" where it is not set.
	styles  string
	vocab   []string
	section string
	based   []string
	checks  map[string]check
	// minAlert is MinAlertLevel as written.
	minAlert string
}

// readConfig reads the request's config: none, or one file.
func readConfig(config []wire.Config) (settings, error) {
	s := settings{checks: map[string]check{}}
	if err := plugin.RefuseUnsafePaths(config); err != nil {
		return s, err
	}
	if len(config) == 0 {
		return s, nil
	}
	if len(config) > 1 {
		return s, plugin.Refusedf("/config/1/path", "the plugin reads one config, and %s is a second", config[1].Path)
	}
	c := config[0]
	s.name = path.Clean(c.Path)
	if !slices.Contains(configNames, s.name) {
		return s, plugin.Refusedf("/config/0/path", "%s is not a Vale config the plugin reads: %s", c.Path, strings.Join(configNames, ", "))
	}
	if c.Data == nil {
		return s, plugin.Refusedf("/config/0/path", "%s came with no bytes (a file over 1 MiB), and a Vale config is not that long", c.Path)
	}
	return s, s.parse(c.Data.Text())
}

func refused(line int, format string, args ...any) error {
	return plugin.Refusedf("/config/0/data", "line %d: %s", line, fmt.Sprintf(format, args...))
}

// parse reads the INI text. It takes only the plain form, so that what it reads is what Vale reads: no quotes,
// continuation lines, variables, repeated keys or repeated sections.
func (s *settings) parse(text string) error {
	section := ""
	seen := map[string]bool{}
	for i, line := range strings.Split(strings.TrimPrefix(text, "\uFEFF"), "\n") {
		n := i + 1
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' || line[0] == ';' {
			continue
		}
		if line[0] == '[' {
			name, ok := strings.CutSuffix(line[1:], "]")
			if !ok || sections[name] == nil {
				return refused(n, "%s is no section the plugin takes: it takes one of [*], [*.md] and [*.{md,markdown}]", line)
			}
			if s.section != "" {
				return refused(n, "a second section would give files other rules, and the entries are one set for every file")
			}
			s.section, section = name, name
			continue
		}
		// Vale starts a comment at a space and #, and at a space and ; only on a line with no space and #. A tab
		// starts none. A line that could be read another way is refused.
		if strings.Contains(line, "\t#") || strings.Contains(line, "\t;") || (strings.Contains(line, " #") && strings.Contains(line, " ;")) {
			return refused(n, "a comment starts after one space: a tab before # or ;, or both signs on one line, is not read as you would expect")
		}
		for _, cut := range []string{" #", " ;"} {
			line, _, _ = strings.Cut(line, cut)
		}
		key, value, ok := strings.Cut(line, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !ok || key == "" || strings.Contains(key, ":") || strings.ContainsAny(line, "\"'`\\$~") || strings.Contains(value, "%(") {
			return refused(n, "the plugin reads a line of the form key = value, with no quotes, backslashes or variables")
		}
		if seen[key] {
			return refused(n, "%s is set twice", key)
		}
		seen[key] = true
		if why, no := refusedKeys[key]; no {
			return refused(n, "%s is set, and %s", key, why)
		}
		if err := s.set(n, section, key, value); err != nil {
			return err
		}
	}
	return nil
}

func (s *settings) set(n int, section, key, value string) error {
	switch {
	case section == "" && key == "StylesPath":
		joined := path.Join(path.Dir(s.name), value)
		if value == "" || path.IsAbs(value) || joined == ".." || strings.HasPrefix(joined, "../") ||
			joined == "." || strings.ContainsAny(value, ":*?[{") {
			return refused(n, "StylesPath is %q, and it must be a folder inside the project, named plainly", value)
		}
		s.styles = joined
	case section == "" && key == "MinAlertLevel":
		s.minAlert = value
	case section == "" && key == "Vocab":
		for _, v := range list(value) {
			if v == none {
				s.vocab = nil
				continue
			}
			if !styleName.MatchString(v) {
				return refused(n, "%q is no vocabulary name", v)
			}
			s.vocab = append(s.vocab, v)
		}
	case section != "" && key == "BasedOnStyles":
		for _, v := range list(value) {
			if v == none {
				s.based = nil
				continue
			}
			if !styleName.MatchString(v) {
				return refused(n, "%q is no style name", v)
			}
			s.based = append(s.based, v)
		}
	case section != "" && ruleKey.MatchString(key):
		switch value {
		case "YES":
			s.checks[key] = check{on: true}
		case "NO":
			s.checks[key] = check{}
		case "suggestion", "warning", "error":
			s.checks[key] = check{on: true, level: value}
		default:
			return refused(n, "%s is %q, and a rule's line is YES, NO, suggestion, warning or error", key, value)
		}
	default:
		return refused(n, "%s is no key the plugin knows here, so it cannot tell what it does to the check", key)
	}
	return nil
}

func list(v string) []string {
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// none is the word that, in a list, clears what stands before it.
const none = "NONE"

// builtin is the style Vale holds itself.
const builtin = "Vale"

// needsStyles is whether the entries need files of StylesPath.
func (s settings) needsStyles() bool {
	return len(s.vocab) > 0 || slices.ContainsFunc(s.based, func(n string) bool { return n != builtin })
}
