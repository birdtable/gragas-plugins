package main

import (
	"encoding/json"
	"maps"
	"path"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// readFiles is the files the plan's read steps found, by path.
func readFiles(have []wire.Result) map[string]wire.File {
	out := map[string]wire.File{}
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			out[path.Clean(f.Path)] = f
		}
	}
	return out
}

// levelOf is the level of one rule file, as Vale reads it: "warning" where the file names none.
func levelOf(f wire.File) (string, error) {
	var rule struct {
		Extends string `yaml:"extends"`
		Level   string `yaml:"level"`
	}
	if err := yaml.Unmarshal(f.Data.Data, &rule); err != nil {
		return "", plugin.Refusedf("/have", "%s does not parse as a rule, so Vale would not load it: %v", f.Path, err)
	}
	switch {
	case rule.Extends == "":
		return "", plugin.Refusedf("/have", "%s names no extends, so Vale would not load it", f.Path)
	case rule.Extends == "script":
		return "", plugin.Refusedf("/have", "%s is a script rule: a program of the project's the plugin does not serve", f.Path)
	case strings.Contains(rule.Extends, "."):
		return "", plugin.Refusedf("/have", "%s extends %s, another rule, whose level and type it takes, and the plugin does not follow it", f.Path, rule.Extends)
	}
	switch rule.Level {
	case "":
		return "warning", nil
	case "suggestion", "warning", "error":
		return rule.Level, nil
	}
	return "", plugin.Refusedf("/have", "%s has the level %q, and Vale has suggestion, warning and error", f.Path, rule.Level)
}

// styleRules is every rule of one style of StylesPath and its level. Like Vale, it reads .yml before .yaml, leaves
// out test files, and skips folders that start with a dot or an underscore.
func styleRules(files map[string]wire.File, styles, style string) (map[string]string, error) {
	dir := path.Join(styles, style) + "/"
	out := map[string]string{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		rest, ok := strings.CutPrefix(p, dir)
		ext := path.Ext(p)
		if !ok || (ext != ".yml" && ext != ".yaml") || strings.HasSuffix(p, ".test"+ext) {
			continue
		}
		// A dot or an underscore leaves out a folder alone: a file of that name is a rule like any other.
		if strings.Contains(rest, "/") {
			if rest[0] == '.' || rest[0] == '_' {
				continue
			}
			return nil, plugin.Refusedf("/have", "%s is in a folder below its style: the plugin keys a rule as Style.Rule", p)
		}
		key := style + "." + strings.TrimSuffix(rest, ext)
		if !ruleKey.MatchString(key) {
			return nil, plugin.Refusedf("/have", "%s does not name a rule as Style.Rule", p)
		}
		if _, set := out[key]; set {
			continue // .yaml beside the .yml Vale prefers
		}
		f := files[p]
		level, err := levelOf(f)
		if err != nil {
			return nil, err
		}
		out[key] = level
	}
	if len(out) == 0 {
		return nil, plugin.Refusedf("/config/0/data", "the style %s has no rule file below %s, so its rules cannot be listed", style, styles)
	}
	return out, nil
}

// vocabulary is the words of the file of that name in every vocabulary the config names, sorted, each once.
func vocabulary(files map[string]wire.File, s settings, name string) []string {
	var out []string
	for _, v := range s.vocab {
		f, ok := files[path.Join(s.styles, "config", "vocabularies", v, name)]
		if !ok {
			continue
		}
		for _, l := range strings.Split(f.Data.Text(), "\n") {
			if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "# ") {
				out = append(out, l)
			}
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// shown is the options of a rule that is on: the words its findings depend on and no config line says. Accepted
// words drop findings of every rule; rejected ones are what Vale.Avoid reports. nil where there are none.
func shown(files map[string]wire.File, s settings, key string) (wire.Value, error) {
	words := map[string][]string{}
	if w := vocabulary(files, s, "accept.txt"); len(w) > 0 {
		words["accept"] = w
	}
	if w := vocabulary(files, s, "reject.txt"); len(w) > 0 && key == builtin+".Avoid" {
		words["reject"] = w
	}
	if len(words) == 0 {
		return nil, nil
	}
	return json.Marshal(map[string]any{"vocabulary": words})
}

// unread refuses a file Vale reads and the plugin does not: any file of .vale-config, and a vocabulary's word list
// other than accept.txt and reject.txt directly in its folder.
func unread(s settings, files map[string]wire.File) error {
	if len(s.vocab) > 0 && s.styles == "" {
		return plugin.Refusedf("/config/0/data", "a vocabulary is named and no StylesPath says where it is")
	}
	if err := spelled(s, files); err != nil {
		return err
	}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if rest, ok := strings.CutPrefix(p, path.Join(s.styles, ".vale-config")+"/"); ok && !strings.Contains(rest, "/") {
			return plugin.Refusedf("/have", "%s is a package's config, which Vale merges into the project's, and the plugin does not read it", p)
		}
		for _, v := range s.vocab {
			rest, ok := strings.CutPrefix(p, path.Join(s.styles, "config", "vocabularies", v)+"/")
			if ok && (strings.Contains(rest, "/") || rest == "vocab.yml" || rest == "vocab.yaml") {
				return plugin.Refusedf("/have", "%s is a word list Vale reads and the plugin does not", p)
			}
		}
	}
	return nil
}

// spelled holds the names below StylesPath to one answer on every disk, one that folds case among them: a named
// vocabulary has a file read at its exact name, no folder or word list of it differs by case alone, and no folder has
// the name of Vale's own style.
func spelled(s settings, files map[string]wire.File) error {
	if s.styles == "" {
		return nil
	}
	vocabularies := path.Join(s.styles, "config", "vocabularies") + "/"
	read := map[string]bool{}
	for _, p := range slices.Sorted(maps.Keys(files)) {
		if rest, ok := strings.CutPrefix(p, vocabularies); ok {
			folder, _, _ := strings.Cut(rest, "/")
			for _, v := range s.vocab {
				if folder != v && strings.EqualFold(folder, v) {
					return plugin.Refusedf("/have", "%s is in a folder that differs by case alone from the vocabulary %s", p, v)
				}
			}
			name := path.Base(rest)
			for _, v := range s.vocab {
				for _, list := range []string{"accept.txt", "reject.txt"} {
					if rest == v+"/"+name && name != list && strings.EqualFold(name, list) {
						return plugin.Refusedf("/have", "%s differs by case alone from %s, the name Vale reads", p, list)
					}
				}
			}
			read[folder] = true
		}
		if rest, ok := strings.CutPrefix(p, s.styles+"/"); ok {
			if folder, _, below := strings.Cut(rest, "/"); below && strings.EqualFold(folder, builtin) {
				return plugin.Refusedf("/have", "%s is in a folder with the name of Vale's own style", p)
			}
		}
	}
	for _, v := range s.vocab {
		if !read[v] {
			return plugin.Refusedf("/config/0/data", "the vocabulary %s is named and no file of it was read below %s", v, vocabularies)
		}
	}
	return nil
}

// rules is every rule the config runs or turns off, and its level: "" for one that is off.
func rules(s settings, files map[string]wire.File) (map[string]string, error) {
	if err := unread(s, files); err != nil {
		return nil, err
	}
	// Vale's own rules are all errors.
	own := map[string]string{builtin + ".Repetition": "error", builtin + ".Spelling": "error"}
	if len(vocabulary(files, s, "accept.txt")) > 0 {
		own[builtin+".Terms"] = "error"
	}
	if len(vocabulary(files, s, "reject.txt")) > 0 {
		own[builtin+".Avoid"] = "error"
	}
	out := map[string]string{}
	for _, style := range s.based {
		if style == builtin {
			maps.Copy(out, own)
			continue
		}
		if s.styles == "" {
			return nil, plugin.Refusedf("/config/0/data", "the style %s is named and no StylesPath says where it is", style)
		}
		found, err := styleRules(files, s.styles, style)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, found)
	}
	for _, key := range slices.Sorted(maps.Keys(s.checks)) {
		c := s.checks[key]
		if !c.on {
			out[key] = ""
			continue
		}
		level, err := loaded(s, files, own, out, key)
		if err != nil {
			return nil, err
		}
		if c.level != "" {
			level = c.level
		}
		out[key] = level
	}
	return out, nil
}

// loaded is the level Vale loads a rule at that a line turns on. Vale passes over a rule it has not without a word,
// so one is refused: of its own style it has only own, of a BasedOnStyles style the files of the style, in based,
// and of another style the rule's file, read whether or not the line gives a level.
func loaded(s settings, files map[string]wire.File, own, based map[string]string, key string) (string, error) {
	style, name, _ := strings.Cut(key, ".")
	switch {
	case style == builtin:
		if level, ok := own[key]; ok {
			return level, nil
		}
		return "", plugin.Refusedf("/config/0/data", "%s is turned on and Vale has no such rule here: its own are Repetition and Spelling, and Terms and Avoid where a vocabulary has a word for them", key)
	case slices.Contains(s.based, style):
		if level, ok := based[key]; ok {
			return level, nil
		}
	case s.styles != "":
		for _, ext := range []string{".yml", ".yaml"} {
			if f, ok := files[path.Join(s.styles, style, name+ext)]; ok {
				return levelOf(f)
			}
		}
	}
	return "", plugin.Refusedf("/config/0/data", "%s is turned on and there is no rule file for it below StylesPath, so Vale would check nothing", key)
}
