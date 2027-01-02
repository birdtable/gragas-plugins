package main

import (
	"encoding/json"
	"path"
	"regexp"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// zonesRule reads its zones from the folder ESLint runs in, so a run from a package's folder would match no zone and say
// nothing, and it passes over an import it cannot resolve. The built file sets its basePath to the root, and resolves
// imports as TypeScript does.
const zonesRule = "import-x/no-restricted-paths"

const (
	resolverPackage = "eslint-import-resolver-typescript"
	resolverImport  = "import { createTypeScriptImportResolver } from \"" + resolverPackage + "\";\n"
	pathImport      = "import path from \"node:path\";\n"
	// upToRoot leads from .gragas/presets/eslint/, where the built file stands, to the repository's root. The path is
	// left as it is written: it says that the built file set it, and no person.
	upToRoot = "/../../.."
	rootMark = "gragas:root"
	rootPath = "import.meta.dirname + \"" + upToRoot + "\""
	// resolverSettings has every tsconfig.json and jsconfig.json of the repository, so that a path alias of a package's
	// own holds in a run from the root too. The patterns are relative: a folder's name may hold glob characters. The
	// second leaves node_modules out, which the resolver's own ignore does not do for a pattern that starts with "..".
	resolverSettings = "    \"settings\": {\n      \"import-x/resolver-next\": [\n        createTypeScriptImportResolver({\n" +
		"          project: [\"**/{ts,js}config.json\", \"!**/node_modules/**\"].map((glob) =>\n" +
		"            glob.replace(\"**\", path.join(path.relative(process.cwd(), " + rootPath + "), \"**\"))),\n" +
		"          noWarnOnMultipleProjects: true\n        })\n      ]\n    }\n"
)

// rooted is the rule's value with rootMark as the basePath of its options, where they hold zones and no basePath.
func rooted(value json.RawMessage) (json.RawMessage, error) {
	var parts []json.RawMessage
	var options map[string]json.RawMessage
	if json.Unmarshal(value, &parts) != nil || len(parts) < 2 || json.Unmarshal(parts[1], &options) != nil ||
		options["zones"] == nil || options["basePath"] != nil {
		return value, nil
	}
	var err error
	if options["basePath"], err = marshal(rootMark); err != nil {
		return nil, plugin.Bugf("preset: %v", err)
	}
	if parts[1], err = marshal(options); err != nil {
		return nil, plugin.Bugf("preset: %v", err)
	}
	return marshal(parts)
}

// writtenMember is the basePath as the built file writes it, which moves no folder of files or ignores.
const writtenMember = "\"basePath\": " + rootPath

// shown is a rule's value as the built file writes it: each mark is the JavaScript that finds the root.
func shown(value string) string {
	value = strings.ReplaceAll(value, quote(rootMark), rootPath)
	value = markedStylesheet.ReplaceAllStringFunc(value, func(marked string) string {
		named := marked[len(stylesheetMark)+1 : len(marked)-1]
		if strings.HasPrefix(named, "/") { // absolute: checked as it is written
			return "stylesheet(\"" + named + "\")"
		}
		return "stylesheet(import.meta.dirname + \"" + upToRoot + "/" + named + "\")"
	})
	return strings.ReplaceAll(value, "\""+rootMark+"/", "import.meta.dirname + \""+upToRoot+"/")
}

var markedStylesheet = regexp.MustCompile(`"` + stylesheetMark + `((?:[^"\\]|\\.)*)"`)

// unrooted takes what the built file writes before a path out of the options read: ESLint prints this machine's path,
// and the next build writes it again. The built file's basePath goes whole. A path a person wrote stays.
func unrooted(entries []wire.Entry, root string) error {
	for i := range entries {
		if entries[i].Key != zonesRule && !strings.HasPrefix(entries[i].Key, tailwindPrefix) {
			continue
		}
		if err := unroot(&entries[i].Options, root); err != nil {
			return err
		}
		for j := range entries[i].Except {
			if err := unroot(&entries[i].Except[j].Options, root); err != nil {
				return err
			}
		}
	}
	return nil
}

// builtFolder is the built file's folder, as it ends what ESLint prints for import.meta.dirname there.
var builtFolder = "/" + path.Dir(builtTarget)

// throughBuilt is what at names below the root, "" for the root itself, where it goes there as the built file writes
// it: by an absolute path of its own folder and then upToRoot. Any other path with those steps leaves the project.
// root is the project's, with "/" between steps, as builtRoot read it; where it is "" any root is taken.
func throughBuilt(at, root string) (below string, ok bool) {
	slashed := strings.ReplaceAll(at, `\`, "/") // Windows prints the folder with backslashes, one byte each
	i := strings.Index(slashed, builtFolder+upToRoot)
	absolute := strings.HasPrefix(slashed, "/") || len(slashed) > 1 && slashed[1] == ':'
	if i < 0 || !absolute || root != "" && slashed[:i] != root {
		return "", false
	}
	rest := at[i+len(builtFolder+upToRoot):]
	if rest == "" {
		return "", true
	}
	return strings.CutPrefix(rest, "/")
}

// builtRoot is the root as ESLint printed it for the built file alone: what stands before the built file's folder in
// a path of its own. "" where the prints hold none.
func builtRoot(prints []wire.Result) string {
	for _, result := range prints {
		if result.Stdout == nil {
			continue
		}
		var print struct {
			Rules map[string][]json.RawMessage `json:"rules"`
		}
		if json.Unmarshal(result.Stdout.Data, &print) != nil {
			continue
		}
		for rule, setting := range print.Rules {
			if rule != zonesRule && !strings.HasPrefix(rule, tailwindPrefix) {
				continue
			}
			for _, option := range setting {
				var members map[string]any
				if json.Unmarshal(option, &members) != nil {
					continue
				}
				for _, key := range append([]string{"basePath"}, pathOptions...) {
					named, _ := members[key].(string)
					if root, _, ok := strings.Cut(strings.ReplaceAll(named, `\`, "/"), builtFolder+upToRoot); ok {
						return root
					}
				}
			}
		}
	}
	return ""
}

func unroot(options *wire.Value, root string) error {
	var members map[string]json.RawMessage
	if json.Unmarshal(*options, &members) != nil {
		return nil
	}
	changed := false
	for _, key := range append([]string{"basePath"}, pathOptions...) {
		var named string
		if json.Unmarshal(members[key], &named) != nil {
			continue
		}
		below, ok := throughBuilt(named, root)
		switch {
		case !ok:
		case key == "basePath" && below == "":
			delete(members, key)
			changed = true
		case key != "basePath" && below != "":
			written, err := marshal(below)
			if err != nil {
				return plugin.Bugf("read: %v", err)
			}
			members[key], changed = written, true
		}
	}
	if !changed {
		return nil
	}
	b, err := marshal(members)
	if err != nil {
		return plugin.Bugf("read: %v", err)
	}
	*options = wire.Value(b)
	return nil
}
