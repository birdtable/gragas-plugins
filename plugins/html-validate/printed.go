package main

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/scratch"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// A run checks with the config --print-config wrote and not with the project's own file, so what is judged is what
// runs. What the print cannot hold refuses the run.
const (
	wrapperName = "gragas-print.mjs"
	printedName = "gragas-printed.json"
	unprintable = "gragas-unprintable: "
)

// wrapper stands between the run's config and the project's: the print drops a function and writes a regular
// expression as {}, so the config, and each one it extends by a path or a package, is loaded as html-validate loads it
// and walked before html-validate takes it. Named on stderr: each member JSON cannot hold, each config that does not
// load, plugins and transform in any of them, and an extends that is no list of names html-validate could load.
const wrapper = `import { realpathSync } from "node:fs";
import { dirname, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const library = resolve(dirname(realpathSync(process.argv[1])), "../dist/esm/index.js");
const { configPresets, esmResolver } = await import(pathToFileURL(library).href);
const resolver = esmResolver();
const load = async (id) => {
  try {
    return await resolver.resolveConfig(id, { cache: false });
  } catch {
    return null;
  }
};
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
const seen = new Set();
const follow = async (config, at) => {
  walk(config, at, new Set());
  const under = at ? at + "." : "";
  const { plugins, transform, extends: bases } = config;
  if (plugins !== undefined && !(Array.isArray(plugins) && plugins.length === 0)) found.push(under + "plugins (it loads plugins)");
  if (transform !== undefined && Object.keys(Object(transform)).length) found.push(under + "transform (it sets transform)");
  if (bases === undefined) return;
  if (!Array.isArray(bases)) {
    found.push(under + "extends (it is no list)");
    return;
  }
  for (const [i, id] of bases.entries()) {
    const here = under + "extends." + i;
    if (typeof id !== "string") {
      found.push(here + " (it is not a text)");
      continue;
    }
    if (id.startsWith("html-validate:")) {
      if (!Object.hasOwn(configPresets, id)) found.push(here + " (" + id + " is no preset of html-validate)");
      continue;
    }
    if (seen.has(id)) continue;
    seen.add(id);
    const extended = await load(id);
    if (extended) await follow(extended, here);
    else found.push(here + " (" + id + " cannot be loaded)");
  }
};
const config = await load(fileURLToPath(new URL(%s, import.meta.url)));
if (config) await follow(config, "");
else found.push("the config itself (it cannot be loaded)");
if (found.length) process.stderr.write(%q + found.join(", ") + "\n");

export default config ?? {};
`

// wrapped is the wrapper placed over the config name.
func wrapped(name string) wire.File {
	from, _ := json.Marshal("./" + name)
	return wire.File{Path: wrapperName, Data: wire.Bytes{Data: fmt.Appendf(nil, wrapper, from, unprintable)}}
}

// reprinted is the config the run takes: the printed one, with what it extends already in it, and root.
func reprinted(print *wire.Result, dir string) (wire.File, error) {
	// The wrapper's line is read first: a config that does not load also fails the print.
	if print.Stderr != nil {
		if _, rest, ok := strings.Cut(print.Stderr.Text(), unprintable); ok {
			members, _, _ := strings.Cut(rest, "\n")
			return wire.File{}, plugin.Refusedf("/config/0/data", "the config cannot be checked as printed, at %s: give each named member as a value JSON holds, take out plugins and transform, and name configs that load, to run the check", members)
		}
	}
	printed, err := printedConfig([]wire.Result{*print}, dir)
	if err != nil {
		return wire.File{}, err
	}
	if _, err := configWide(printed); err != nil {
		return wire.File{}, err
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(printed, &doc); err != nil {
		return wire.File{}, plugin.Unreadablef("/have", "html-validate printed no config: %v", err)
	}
	delete(doc, "extends")
	doc["root"] = json.RawMessage("true")
	// html-validate 11.29.0 crashes on a disable comment where the rule no-unused-disable is not loaded. Off, it is
	// loaded and reports nothing.
	rules := map[string]json.RawMessage{}
	if raw, ok := doc["rules"]; ok {
		if err := json.Unmarshal(raw, &rules); err != nil {
			return wire.File{}, plugin.Unreadablef("/have", "the printed rules are no object: %v", err)
		}
	}
	if _, ok := rules["no-unused-disable"]; !ok {
		rules["no-unused-disable"] = json.RawMessage(`"off"`)
	}
	with, err := json.Marshal(rules)
	if err != nil {
		return wire.File{}, plugin.Bugf("the printed rules did not encode: %v", err)
	}
	doc["rules"] = with
	body, err := json.Marshal(doc)
	if err != nil {
		return wire.File{}, plugin.Bugf("the printed config did not encode: %v", err)
	}
	return wire.File{Path: printedName, Data: wire.Bytes{Data: body}}, nil
}

// mostDumps is the most steps that dump tokens: a plan gives 16 steps at most, and one of them is the check.
const mostDumps = 15

// grouped splits the fixtures into the groups that are dumped one step each: one file a step up to mostDumps.
func grouped(fixtures []string) [][]string {
	n := min(len(fixtures), mostDumps)
	out := make([][]string, 0, n)
	for i := range n {
		out = append(out, fixtures[i*len(fixtures)/n:(i+1)*len(fixtures)/n])
	}
	return out
}

// checks is the final round: a dump of the tokens of each group, which shows the files html-validate reads and their
// comments, and then the check. The first step places what none before it placed.
func checks(config string, fixtures []string, place []wire.File) []wire.Step {
	run := func(args ...string) *wire.Run {
		return &wire.Run{Program: "html-validate", Level: wire.LevelIsolated, Argv: append([]string{"--config", "{scratch}/" + config}, args...)}
	}
	steps := []wire.Step{}
	for _, group := range grouped(fixtures) {
		dump := run("--dump-tokens")
		for _, f := range group {
			dump.Argv = append(dump.Argv, "{scratch}/"+f)
		}
		steps = append(steps, wire.Step{Run: dump})
	}
	check := run("--formatter", "json")
	for _, f := range fixtures {
		check.Argv = append(check.Argv, "{scratch}/"+f)
	}
	steps = append(steps, wire.Step{Run: check})
	steps[0].Run.Place = place
	return steps
}

// disableKey is the key of the warning a comment that switches rules off is reported as.
const disableKey = "html-validate-disable"

// dumped is what the dumps of the tokens show: the fixtures html-validate read, and a warning for each comment that
// switches rules off. Why is set where the dumps are not whole.
type dumped struct {
	read     map[string]bool
	comments []wire.Finding
	why      string
}

func tokens(runs []wire.Result, fixtures []string, dir string) dumped {
	out := dumped{read: map[string]bool{}}
	for _, run := range runs {
		if run.Cut != nil && *run.Cut {
			out.why = "the list of tokens was cut short: html-validate prints every token, and these files hold too many for this check"
			continue
		}
		// A step whose files are all left out reads none, and the missing files are named.
		if run.Stderr != nil && strings.Contains(run.Stderr.Text(), "No files matching patterns") {
			continue
		}
		if run.Exit == nil || *run.Exit != 0 || run.Stdout == nil {
			out.why = "html-validate did not list the files' tokens: " + said(&run, dir)
			continue
		}
		kind, data := "", ""
		for _, line := range strings.Split(string(run.Stdout.Raw()), "\n") {
			if v, ok := strings.CutPrefix(line, "TOKEN: "); ok {
				kind, data = v, ""
			} else if v, ok := strings.CutPrefix(line, "  Data: "); ok {
				data = v
			} else if v, ok := strings.CutPrefix(line, "  Location: "); ok {
				out.token(kind, data, v, fixtures, dir)
			}
		}
	}
	return out
}

// token reads one token at file:line:column.
func (d *dumped) token(kind, data, at string, fixtures []string, dir string) {
	if kind != "EOF" && kind != "DIRECTIVE" {
		return
	}
	rest, column, ok := cutLast(at)
	file, line, ok2 := cutLast(rest)
	p, inside := relative(file, dir)
	if !ok || !ok2 || !inside || !slices.Contains(fixtures, p) {
		d.why = "html-validate listed the tokens of " + scratch.Text(at, dir) + ", which is not in a fixture"
		return
	}
	if kind == "EOF" {
		d.read[p] = true
		return
	}
	var text string
	if json.Unmarshal([]byte(data), &text) != nil {
		d.why = "html-validate listed a comment of " + p + " that cannot be read"
		return
	}
	if !strings.Contains(text, disableKey) {
		return
	}
	d.comments = append(d.comments, wire.Finding{Key: disableKey, Message: "a comment switches rules off here: " + strings.Join(strings.Fields(text), " "), Path: p, Line: line, Column: column, Severity: wire.SeverityWarning})
}

// cutLast splits a number off the last colon.
func cutLast(s string) (string, int, bool) {
	i := strings.LastIndex(s, ":")
	if i < 0 {
		return s, 0, false
	}
	n, err := strconv.Atoi(s[i+1:])
	return s[:i], n, err == nil
}

func sorted(findings []wire.Finding) []wire.Finding {
	slices.SortStableFunc(findings, func(a, b wire.Finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Column, b.Column), cmp.Compare(a.Key, b.Key), cmp.Compare(a.Message, b.Message))
	})
	return findings
}

// read is what the dumps show of the fixtures, and why the check is none where a fixture was not read. The steps are
// the print, where the project has a config, the dumps and the check.
func read(req wire.FindingsRequest, config string) (dumped, string) {
	var runs []wire.Result
	for _, r := range req.Have {
		if r.Kind == wire.KindRun {
			runs = append(runs, r)
		}
	}
	first := 0
	if config != "" {
		first = 1
	}
	if len(runs) != first+len(grouped(req.Fixtures))+1 {
		return dumped{}, "not every step of the check ran"
	}
	out := tokens(runs[first:len(runs)-1], req.Fixtures, req.Scratch)
	if out.why != "" {
		return out, ""
	}
	var missing []string
	for _, f := range req.Fixtures {
		if !out.read[f] {
			missing = append(missing, f)
		}
	}
	if len(missing) > 0 {
		return out, "html-validate did not read " + strings.Join(missing, ", ") + ": an .htmlvalidateignore leaves it out, so it was not checked"
	}
	return out, ""
}
