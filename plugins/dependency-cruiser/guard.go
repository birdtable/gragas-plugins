package main

import (
	"fmt"
	"regexp"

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

// unprinted is an option the report does not print, so no entry could say it: a name added to builtInModules takes the
// finding on a missing module away.
var unprinted = regexp.MustCompile(`\bbuiltInModules\b`)

// refuseUnsaidOption refuses a config that names it, by the text of the config.
func refuseUnsaidOption(config []wire.Config) error {
	for i, f := range config {
		if f.Data != nil && unprinted.MatchString(f.Data.Text()) {
			return plugin.Refusedf(fmt.Sprintf("/config/%d/data/text", i), "the config file %q sets builtInModules, which can leave a finding out and which the report does not print", f.Path)
		}
	}
	return nil
}

// refuseRuleWithNoFrom refuses a preset entry with no options. A forbidden rule's from is its options, and
// dependency-cruiser refuses a forbidden rule that has none (recorded at 18.9.0: "must have required property 'from'"),
// so a preset written from it would be a config the tool does not load. An empty from ({}) is refused too: the preset
// writes no options that hold no member. A rule over every module names them, as {"path": "."} does.
func refuseRuleWithNoFrom(entries []wire.PresetEntry) error {
	for i, e := range entries {
		if len(e.Options) == 0 || string(e.Options) == "null" || string(e.Options) == "{}" {
			return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "the rule %q has no options: a dependency-cruiser rule's options are its from, the modules it applies to, and the tool refuses a forbidden rule with none", e.Key)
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
