package main

import (
	"encoding/json"
	"fmt"
	"path"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A run checks with the config --print-config wrote and not with the project's own file, so what is judged is what
// runs. What the print cannot hold ends the run as not run.
const (
	wrapperName = "gragas-print.mjs"
	printedName = "gragas-printed.json"
	unprintable = "gragasUnprintable"
)

// wrapper prints a JavaScript config: the print drops a function and writes a regular expression as {}, so the
// object is walked before Stylelint takes it, and each member JSON cannot hold is named.
const wrapper = `import * as loaded from %s;

const config = loaded.default ?? loaded;
const found = [];
const walk = (value, at, above) => {
  if (value === null || value === undefined || typeof value === "string" || typeof value === "boolean") return;
  if (typeof value === "number") {
    if (!Number.isFinite(value)) found.push(at);
    return;
  }
  const proto = typeof value === "object" ? Object.getPrototypeOf(value) : undefined;
  const plain = Array.isArray(value) || proto === null || (proto !== undefined && Object.getPrototypeOf(proto) === null);
  if (!plain || above.has(value)) {
    found.push(at);
    return;
  }
  above.add(value);
  for (const key of Object.keys(value)) walk(value[key], at ? at + "." + key : key, above);
  above.delete(value);
};
walk(config, "", new Set());
// What stands under extends may hold overrides of its own, and a name there is a package's config.
let named = false;
const under = (value, at) => {
  const list = Array.isArray(value) ? value : [value];
  for (const [i, one] of list.entries()) {
    const here = Array.isArray(value) ? at + "." + i : at;
    if (typeof one === "string") named = true;
    else if (Array.isArray(one)) found.push(here);
    else if (one && typeof one === "object") {
      if ("overrides" in one) found.push(here + ".overrides");
      if ("extends" in one) under(one.extends, here + ".extends");
    }
  }
};
if (!found.length && config?.extends !== undefined) under(config.extends, "extends");
// The print is of one .css file, so nothing an override gives is in it for any other.
for (const [i, one] of [config?.overrides ?? []].flat().entries()) {
  for (const key of Object.keys(one ?? {})) if (key !== "files" && key !== "name") found.push("overrides." + i + "." + key);
}

export default found.length ? { rules: {}, %s: found } : named ? { ...config, %s: true } : config;
`

func javascript(name string) bool {
	ext := path.Ext(name)
	return ext == ".js" || ext == ".mjs" || ext == ".cjs"
}

// printing is the step that prints the config for the probe.
func printing(name string) *wire.Run {
	run := &wire.Run{Program: "stylelint", Level: wire.LevelIsolated, Place: []wire.File{{Path: probeName, Data: wire.Bytes{Data: []byte{}}}}}
	config := name
	if javascript(name) {
		config = wrapperName
		from, _ := json.Marshal("./" + name)
		run.Place = append(run.Place, wire.File{Path: wrapperName, Data: wire.Bytes{Data: fmt.Appendf(nil, wrapper, from, unprintable, packaged)}})
	}
	run.Argv = []string{"--print-config", "{scratch}/" + probeName, "--config", "{scratch}/" + config}
	return run
}

// unchecked says why the printed config is not to be run, "" where it holds all of the project's.
func unchecked(print *wire.Result, config []wire.Config, dir string) string {
	name, err := configPath(config)
	if err != nil {
		return err.Error()
	}
	if print == nil || print.Exit == nil || *print.Exit != 0 || print.Stdout == nil || (print.Cut != nil && *print.Cut) {
		if print == nil {
			return "Stylelint's config was not printed before the run"
		}
		return "Stylelint did not print the config: " + said(print, dir)
	}
	var doc struct {
		Unprintable []string `json:"gragasUnprintable"`
	}
	if err := json.Unmarshal(print.Stdout.Raw(), &doc); err != nil {
		return "Stylelint printed no config: " + err.Error()
	}
	if len(doc.Unprintable) > 0 {
		return "the config cannot be printed whole, at " + strings.Join(doc.Unprintable, ", ")
	}
	if err := hiding(print.Stdout.Raw(), "/body/config"); err != nil {
		return err.Error()
	}
	if name == "" {
		return ""
	}
	if _, why := underExtends(print.Stdout.Raw(), config, name); why != "" {
		return why
	}
	if javascript(name) {
		return ""
	}
	// The print is of the .css probe, so what an override gives other files is not in it.
	_, text := ownData(config, name)
	own, ok := readDoc(text)
	if !ok {
		return "the overrides of " + name + " cannot be read"
	}
	list, _ := own["overrides"].([]any)
	for i, one := range list {
		override, _ := one.(map[string]any)
		for _, key := range []string{"customSyntax", "plugins"} {
			if _, ok := override[key]; ok {
				return fmt.Sprintf("the config cannot be printed whole, at overrides.%d.%s", i, key)
			}
		}
	}
	return ""
}

// checking is what follows the probe's print: the run with it, and no step where it is not to be run. Where the config
// names a package, round 1 prints each fixture and round 2 runs.
func checking(req wire.PlanRequest, name string) wire.PlanResponse {
	none := wire.PlanResponse{Final: true, Steps: []wire.Step{}}
	runs := runsOf(req.Have)
	if len(runs) == 0 || unchecked(&runs[0], req.Config, req.Scratch) != "" {
		return none
	}
	print := &runs[0]
	if namesPackage(print, req.Config) {
		switch {
		case len(req.Fixtures) > mostPrints:
			return none
		case req.Round == 1:
			return wire.PlanResponse{Steps: eachPrinted(name, req.Fixtures)}
		case differs(print, runs[1:], req.Fixtures, req.Scratch) != "":
			return none
		}
	} else if req.Round != 1 {
		return none
	}
	return checked(printedName, []wire.File{{Path: printedName, Data: wire.Bytes{Data: withoutMark(print.Stdout.Raw())}}}, req.Fixtures)
}

// checked is the run of the fixtures with a config, placed first where it is not there yet.
func checked(config string, place []wire.File, fixtures []string) wire.PlanResponse {
	run := &wire.Run{Program: "stylelint", Level: wire.LevelIsolated, Place: place}
	run.Argv = []string{"--formatter", "json", "--config", "{scratch}/" + config, "--output-file", "{scratch}/" + reportName}
	run.Collect = []string{reportName}
	for _, f := range fixtures {
		run.Argv = append(run.Argv, "{scratch}/"+f)
	}
	return wire.PlanResponse{Final: true, Steps: []wire.Step{{Run: run}}}
}
