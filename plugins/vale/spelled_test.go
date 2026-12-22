package main

import (
	"testing"

	"github.com/birdtable/gragas-plugin-sdk/wire"
)

// TestSpelledNames holds names below StylesPath to one answer on every disk. Risk: a disk that folds case hands Vale
// a vocabulary the plugin did not find, and its accepted words drop findings no entry shows.
func TestSpelledNames(t *testing.T) {
	s := settings{styles: "styles", vocab: []string{"base"}}
	for name, c := range map[string]struct {
		paths   []string
		refused bool
	}{
		"the named folder":       {[]string{"styles/config/vocabularies/base/accept.txt"}, false},
		"another case":           {[]string{"styles/config/vocabularies/Base/accept.txt"}, true},
		"both cases":             {[]string{"styles/config/vocabularies/base/accept.txt", "styles/config/vocabularies/Base/accept.txt"}, true},
		"no file of it":          {nil, true},
		"accept by case":         {[]string{"styles/config/vocabularies/base/Accept.txt"}, true},
		"reject by case":         {[]string{"styles/config/vocabularies/base/accept.txt", "styles/config/vocabularies/base/reject.TXT"}, true},
		"a folder of Vale's own": {[]string{"styles/config/vocabularies/base/accept.txt", "styles/Vale/X.yml"}, true},
	} {
		files := map[string]wire.File{}
		for _, p := range c.paths {
			files[p] = wire.File{Path: p}
		}
		if err := spelled(s, files); (err != nil) != c.refused {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// TestUnderscoreFile: a rule file that starts with an underscore is listed, a folder of that name is not.
func TestUnderscoreFile(t *testing.T) {
	rule := wire.Bytes{Data: []byte("extends: existence\n")}
	files := map[string]wire.File{
		"styles/House/_x.yml":     {Path: "styles/House/_x.yml", Data: rule},
		"styles/House/_off/y.yml": {Path: "styles/House/_off/y.yml", Data: rule},
	}
	got, err := styleRules(files, "styles", "House")
	if err == nil && len(got) != 1 {
		t.Errorf("the file _x.yml is not listed: %v", got)
	}
}
