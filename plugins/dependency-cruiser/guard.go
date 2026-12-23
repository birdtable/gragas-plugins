package main

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// refuseUnsafeConfig refuses a request whose config names a path the SDK refuses as unsafe to place a file at
// (plugin.RefuseUnsafePath). The refusal names the path's pointer, so gragas can say which file of the project it was.
func refuseUnsafeConfig(config []wire.Config) error {
	for i, f := range config {
		if err := plugin.RefuseUnsafePath(i, f.Path); err != nil {
			return err
		}
	}
	return nil
}

// reaches matches an import, a dynamic import or a require of a file by a relative or absolute specifier.
var reaches = regexp.MustCompile(`(?:\bfrom|\bimport|\brequire)\s*\(?\s*["']((?:\.{1,2}/|/)[^"']*)["']`)

// extendsList matches the value of an extends member, a text or a list of texts, in JSON or in a JS module.
var extendsList = regexp.MustCompile(`["']?\bextends["']?\s*:\s*(\[[^\]]*\]|["'][^"']*["'])`)

// local matches one text that names a file by a relative or absolute path.
var local = regexp.MustCompile(`["']((?:\.{1,2}/|/)[^"']*)["']`)

// refuseReachingConfig refuses a config whose content imports, requires or extends a file beside it or above it. The
// plan places one config file in its scratch folder, so such a path names a file that is not there: the config reaches
// beyond its one file, and the plan refuses it rather than let the run fail on a path of the caller's tree. An extends
// of a package (dependency-cruiser/configs/recommended) is resolved by the tool and is not refused. The refusal names
// the config's data, so gragas can say which file of the project held it.
func refuseReachingConfig(config []wire.Config) error {
	for i, f := range config {
		if f.Data == nil {
			continue
		}
		text := f.Data.Text()
		at := fmt.Sprintf("/config/%d/data/text", i)
		if m := reaches.FindStringSubmatch(text); m != nil {
			return plugin.Refusedf(at, "the config file %q reaches beyond its one file: it imports %q, and the plan places only the config", f.Path, m[1])
		}
		for _, e := range extendsList.FindAllStringSubmatch(text, -1) {
			if m := local.FindStringSubmatch(e[1]); m != nil {
				return plugin.Refusedf(at, "the config file %q reaches beyond its one file: it extends %q, and the plan places only the config", f.Path, m[1])
			}
		}
	}
	return nil
}

// builtIn matches the builtInModules key, which is not supported.
var builtIn = regexp.MustCompile(`\bbuiltInModules\b`)

// extraScan matches the extraExtensionsToScan key, which is not supported.
var extraScan = regexp.MustCompile(`\bextraExtensionsToScan\b`)

// babel matches the babelConfig key; its group holds a null or undefined set to it, which names no file.
var babel = regexp.MustCompile(`\bbabelConfig\b(["']?\s*:\s*(?:null|undefined)\b)?`)

// commented matches the start of a line that is a comment from its first character on, as a generated config keeps its
// unused keys. It stops at a line end of any kind, and at a * or a backtick.
var commented = regexp.MustCompile("^[ \\t]*//[^\\r\\n\\x{2028}\\x{2029}*`]*")

// uncommented is text without its comment lines. A line after one that ends in a backslash is left as it is.
func uncommented(text string) string {
	lines := strings.Split(text, "\n")
	out := make([]string, len(lines))
	for i, line := range lines {
		if i == 0 || !strings.HasSuffix(strings.TrimSuffix(lines[i-1], "\r"), `\`) {
			line = commented.ReplaceAllString(line, "")
		}
		out[i] = line
	}
	return strings.Join(out, "\n")
}

// quotedText is one closed JavaScript text or template at the start.
var quotedText = regexp.MustCompile(`^(?:"(?:[^"\\\n\r]|\\(?s:.))*"|'(?:[^'\\\n\r]|\\(?s:.))*'|\x60(?:[^\x60\\]|\\(?s:.))*\x60)`)

// unsupported are the keys a config is refused for, as a pattern.
const unsupported = `(?:babelConfig|builtInModules|extraExtensionsToScan)`

// reached matches such a key in a text with no space: the key alone, as a quoted key is, or a path to it. A rule's name,
// as no-babelConfig, is not matched.
var reached = regexp.MustCompile(`(?:^|[^\w-])` + unsupported + `(?:$|[^\w-])`)

// assigned matches such a key given a value inside a text, as a text of YAML or TOML does.
var assigned = regexp.MustCompile(`\b` + unsupported + `["']?\s*[:=]`)

// mayBeSet says whether a text's content may set an unsupported key: it names one as above, or holds a `{`, as a text of
// JSON does.
func mayBeSet(inner string) bool {
	return strings.Contains(inner, "{") || assigned.MatchString(inner) ||
		!strings.ContainsAny(inner, " \t\r\n") && reached.MatchString(inner)
}

// code is the config's text without its comments and without its texts, but for one that may set a key. No pattern, template substitution, HTML comment or unclosed
// part is followed: a text with one keeps all but its comment lines.
func code(text string) string {
	if strings.Contains(text, "<!--") || strings.Contains(text, "-->") {
		return uncommented(text)
	}
	var out strings.Builder
	for i := 0; i < len(text); {
		rest := text[i:]
		switch {
		case strings.HasPrefix(rest, "//"):
			end := strings.IndexAny(rest, "\n\r\u2028\u2029")
			if end < 0 {
				return out.String()
			}
			i += end
		case strings.HasPrefix(rest, "/*"):
			end := strings.Index(rest[2:], "*/")
			if end < 0 {
				return uncommented(text)
			}
			out.WriteByte(' ')
			i += end + 4
		case rest[0] == '/':
			return uncommented(text)
		case rest[0] == '"' || rest[0] == '\'' || rest[0] == '`':
			one := quotedText.FindString(rest)
			if one == "" || rest[0] == '`' && strings.Contains(one, "${") {
				return uncommented(text)
			}
			if mayBeSet(one[1 : len(one)-1]) {
				out.WriteString(one)
			} else {
				out.WriteString(`""`)
			}
			i += len(one)
		default:
			out.WriteByte(rest[0])
			i++
		}
	}
	return out.String()
}

// refuseUnsupportedOption refuses a config that names builtInModules or extraExtensionsToScan, or sets babelConfig, by
// the code of the config. It is a first look: findings.go reads the report for babelConfig and for Node's own modules.
func refuseUnsupportedOption(config []wire.Config) error {
	for i, f := range config {
		if f.Data == nil {
			continue
		}
		text := code(f.Data.Text())
		at := fmt.Sprintf("/config/%d/data/text", i)
		if builtIn.MatchString(text) {
			return plugin.Refusedf(at, "the config file %q sets builtInModules, which is not supported: take the key out", f.Path)
		}
		if extraScan.MatchString(text) {
			return plugin.Refusedf(at, "the config file %q sets extraExtensionsToScan, which is not supported: take the key out", f.Path)
		}
		for _, m := range babel.FindAllStringSubmatch(text, -1) {
			if m[1] == "" {
				return plugin.Refusedf(at, "the config file %q sets babelConfig, which is not supported: take the key out", f.Path)
			}
		}
	}
	return nil
}

// refuseRuleWithNoFrom refuses a preset entry with no options. A forbidden rule's from is its options, and
// dependency-cruiser refuses a forbidden rule that has none (recorded at 18.9.0: "must have required property 'from'"),
// so a preset written from it would be a config the tool does not load. An empty from ({}) is refused too: the preset
// writes no options that hold no member. A rule over every module names them, as {"path": "."} does. Options
// that carry config.options, as an entry read from a config does, are refused too: the preset writes options as the
// rule's from, and that member is the config's, not the rule's.
func refuseRuleWithNoFrom(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if len(e.Options) == 0 || string(e.Options) == "null" || string(e.Options) == "{}" {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "the rule %q has no options: a dependency-cruiser rule's options are its from, the modules it applies to, and the tool refuses a forbidden rule with none", e.Key)
		}
		var from map[string]json.RawMessage
		if json.Unmarshal(e.Options, &from) == nil && from[saidOptions] != nil {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "the rule %q has %s among its options: it says the options of the config the entry was read from, and is no part of the rule's from", e.Key, saidOptions)
		}
	}
	return nil
}

// ranksNothing answers rank before the version guard does: a rule's value is the dependencies it forbids, a mapping no
// order ranks, and the adapter holds no scale. An operation the manifest does not provide answers unsupported, whatever
// tool version the request names.
type ranksNothing struct{ plugin.Plugin }

func (ranksNothing) Rank(wire.RankRequest) (wire.RankResponse, error) {
	return wire.RankResponse{}, plugin.Unsupportedf("this plugin ranks no values: a rule's value is the dependencies it forbids, which no order ranks")
}
