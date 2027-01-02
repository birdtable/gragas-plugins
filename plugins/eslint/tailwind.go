package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// The rules of better-tailwindcss read the project's stylesheet from the folder ESLint runs in, and take Tailwind's own
// theme where they find none. The built file writes each path of their options from the repository's root. Where a
// stylesheet is not there, the rules that name it report each file as not judged, and every other rule judges.
const (
	tailwindPrefix   = "better-tailwindcss/"
	stylesheetKey    = "entryPoint"
	stylesheetImport = "import { statSync } from \"node:fs\";\n"
	stylesheetMark   = "gragas:stylesheet/"
)

// stylesheetCheck is the built file's stylesheet(path), which gives back the path it was asked for. The real plugin's
// object is left as it is while every stylesheet is there. The first that is not changes that object where it stands,
// in this one process: a wrapper would be a second object under one prefix, which ESLint refuses where the project
// registers the plugin too. The plugin's name then holds the missing paths, so --cache keeps no verdict from before.
const stylesheetCheck = `const unjudged = new Map();
const judgeNoStylesheet = () => {
  const plugin = betterTailwind.meta.name;
  for (const rule of Object.values(betterTailwind.rules)) {
    const create = rule.create;
    rule.create = (context) => {
      const named = unjudged.get(context.options[0]?.entryPoint);
      if (named === undefined) {
        return create(context);
      }
      const message = "not judged: " + named + " is not there";
      const source = context.sourceCode;
      // the root of the tree, which is a Program in JavaScript alone
      return { [source.ast.type]: (node) => {
        context.report({ node, message });
        // a report under each comment that disables the rule: ESLint then calls none unused, and --fix removes none
        for (const d of source.getDisableDirectives?.().directives ?? []) {
          const ids = d.value.split(",").map((id) => id.trim()).filter(Boolean);
          if (d.type === "enable" || ids.length > 0 && !ids.includes(context.id)) {
            continue;
          }
          const { start, end } = source.getLoc(d.node);
          const line = d.type === "disable-next-line" ? end.line + 1 : start.line;
          context.report({ loc: d.type === "disable" ? end : { line, column: 0 }, message });
        }
      } };
    };
  }
  return plugin;
};
let judged;
const stylesheet = (path) => {
  let there = false;
  try {
    there = statSync(path).isFile();
  } catch {
    there = false;
  }
  if (!there) {
    const root = import.meta.dirname + "` + upToRoot + `/";
    const printed = (name) => JSON.stringify(name).replace(/[\u007f-\u009f\u2028\u2029]/g,
      (c) => "\\u" + c.charCodeAt(0).toString(16).padStart(4, "0"));
    unjudged.set(path, path.startsWith(root) ? "the stylesheet " + printed(path.slice(root.length)) : "the stylesheet its options name");
    judged ??= judgeNoStylesheet();
    betterTailwind.meta = { ...betterTailwind.meta, name: judged + ", not judged: " + JSON.stringify([...unjudged.keys()].sort()) };
  }
  return path;
};
`

// pathOptions are the options of those rules that name a path.
var pathOptions = []string{stylesheetKey, "cwd", "tsconfig"}

// refuseNoStylesheet refuses a rule that is on and names no stylesheet: with none it judges by Tailwind's default
// theme, which is not the project's.
func refuseNoStylesheet(i int, e wire.PresetEntry) error {
	if e.Off || !strings.HasPrefix(e.Key, tailwindPrefix) {
		return nil
	}
	var options map[string]json.RawMessage
	var stylesheet string
	if json.Unmarshal(e.Options, &options) != nil || json.Unmarshal(options[stylesheetKey], &stylesheet) != nil || stylesheet == "" {
		return plugin.Refusedf(fmt.Sprintf("/entries/%d/options", i), "%s names no %s: without the project's stylesheet it judges by Tailwind's default theme", e.Key, stylesheetKey)
	}
	return nil
}

// fromRoot is the rule's value with a mark before each path that is not absolute, and before an absolute stylesheet,
// which shown writes as JavaScript.
func fromRoot(value json.RawMessage) (json.RawMessage, error) {
	var parts []json.RawMessage
	var options map[string]json.RawMessage
	if json.Unmarshal(value, &parts) != nil || len(parts) < 2 || json.Unmarshal(parts[1], &options) != nil {
		return value, nil
	}
	for key, raw := range options {
		var path string
		if !slices.Contains(pathOptions, key) || json.Unmarshal(raw, &path) != nil || key != stylesheetKey && strings.HasPrefix(path, "/") {
			continue
		}
		marked := rootMark + "/" + path
		if key == stylesheetKey {
			marked = stylesheetMark + path
		}
		written, err := marshal(marked)
		if err != nil {
			return nil, plugin.Bugf("preset: %v", err)
		}
		options[key] = written
	}
	var err error
	if parts[1], err = marshal(options); err != nil {
		return nil, plugin.Bugf("preset: %v", err)
	}
	return marshal(parts)
}
