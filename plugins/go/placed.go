package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/birdtable/gragas-plugin-sdk/plugin"
	"github.com/birdtable/gragas-plugin-sdk/wire"
	"golang.org/x/mod/module"
)

// placed is the one file the build places, placedAt where the engine places it in a project, and shownName the file a
// build only shows.
const (
	shownName = "shown.json"
	placed    = "go-analyzers.json"
	placedAt  = ".gragas/presets/go/" + placed
)

// analyzers is go-analyzers.json: the tool line of the build that runs, "" for the only one, the analyzers that run,
// and their flags, each by the name `go vet` takes it by, <analyzer>.<flag>.
type analyzers struct {
	Build string            `json:"build,omitempty"`
	On    []string          `json:"on"`
	Flags map[string]string `json:"flags"`
}

// word is an analyzer's or a flag's name. It holds no dot, no `=` and no space, so a flag's name reads one way.
var word = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// vetFlags are the names go vet takes as its own (`go help vet` and `go help build`). The plan switches an analyzer on
// with -<name>=true, so one of these would not reach the analyzers: -n is a dry run that ends green with nothing
// checked, and -vettool or -toolexec replaces what runs.
var vetFlags = strings.Fields("C V a asan asmflags buildmode buildvcs c compiler cover covermode coverpkg diff fix flags " +
	"gccgoflags gcflags installsuffix json ldflags linkshared mod modcacherw modfile msan n overlay p pgo pkgdir race " +
	"tags toolexec trimpath v vettool work x " +
	// what neither lists: the analyzers' build takes these two and does nothing, and go has these build flags
	"all source debug-actiongraph debug-runtime-trace debug-trace")

// analyzerName is why name is no analyzer the plan can switch on.
func analyzerName(name string) error {
	if !word.MatchString(name) {
		return fmt.Errorf("%q is no analyzer's name", name)
	}
	if slices.Contains(vetFlags, name) {
		return fmt.Errorf("%q is a flag of go vet", name)
	}
	return nil
}

// readPlaced is the project's placed file among what was gathered. A project with none, or with one that does not read,
// is refused: a run without it would run every analyzer of the build, with no flag.
func readPlaced(have []wire.Result) (analyzers, error) {
	for _, r := range have {
		if r.Kind != wire.KindRead {
			continue
		}
		for _, f := range r.Files {
			if f.Path != placedAt {
				continue
			}
			a, err := parsePlaced(string(f.Data.Raw()))
			if err != nil {
				return a, plugin.Refusedf("/body/have", "%s does not read: %s", placedAt, firstLine(err.Error()))
			}
			return a, nil
		}
	}
	return analyzers{}, plugin.Refusedf("/body/have", "%s is not there, so the analyzers to run are not known", placedAt)
}

// parsePlaced reads go-analyzers.json and nothing looser: the program that reads the same file holds the same rules, so
// the two cannot run different analyzers. Go's decoder would take a key in another letter case, and the last of a key
// given twice.
func parsePlaced(text string) (analyzers, error) {
	a := analyzers{}
	dec := json.NewDecoder(strings.NewReader(text))
	var named []string // the analyzer of each flag
	err := object(dec, func(key string) error {
		switch key {
		case "build":
			if err := str(dec, &a.Build); err != nil {
				return err
			}
			if a.Build != "" && module.CheckImportPath(a.Build) != nil {
				return fmt.Errorf("build %q is not an import path", a.Build)
			}
			return nil
		case "on":
			a.On = []string{}
			return list(dec, func() error {
				var name string
				if err := str(dec, &name); err != nil {
					return err
				}
				if err := analyzerName(name); err != nil {
					return err
				}
				if slices.Contains(a.On, name) {
					return fmt.Errorf("%q is given twice", name)
				}
				a.On = append(a.On, name)
				return nil
			})
		case "flags":
			a.Flags = map[string]string{}
			return object(dec, func(full string) error {
				analyzer, flag, ok := strings.Cut(full, ".")
				if !ok || !word.MatchString(analyzer) || !word.MatchString(flag) {
					return fmt.Errorf("it holds %q, which is no <analyzer>.<flag>", full)
				}
				if err := analyzerName(analyzer); err != nil {
					return err
				}
				named = append(named, analyzer)
				var value string
				if err := str(dec, &value); err != nil {
					return err
				}
				if value == "" {
					return fmt.Errorf("the flag %s is empty", full)
				}
				a.Flags[full] = value
				return nil
			})
		}
		return fmt.Errorf("it has no key %q: it holds build, on and flags", key)
	})
	switch {
	case errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF):
		return a, errors.New("unexpected end of JSON")
	case err != nil:
		return a, err
	case a.On == nil:
		return a, errors.New("it has no on key")
	case len(a.On) == 0:
		return a, errors.New("on is empty, so nothing would be checked")
	case a.Flags == nil:
		return a, errors.New("it has no flags key")
	}
	for _, name := range named {
		if !slices.Contains(a.On, name) {
			return a, fmt.Errorf("a flag is for %q, which is not in on", name)
		}
	}
	return a, ended(dec)
}

// ended is an error when anything but space follows what dec has read. More stops at a closing bracket, so it is asked
// for the next token instead.
func ended(dec *json.Decoder) error {
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return errors.New("more than one value")
	}
	return nil
}

// object reads one JSON object, handing each key to member, which reads its value. A key given twice is refused.
func object(dec *json.Decoder, member func(string) error) error {
	if t, err := dec.Token(); err != nil || t != json.Delim('{') {
		return errors.New("an object is wanted")
	}
	seen := map[string]bool{}
	for dec.More() {
		t, err := dec.Token()
		if err != nil {
			return err
		}
		key, _ := t.(string)
		if seen[key] {
			return fmt.Errorf("the key %q is given twice", key)
		}
		seen[key] = true
		if err := member(key); err != nil {
			return err
		}
	}
	_, err := dec.Token()
	return err
}

// list reads one JSON list, asking item to read each of it.
func list(dec *json.Decoder, item func() error) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	if t != json.Delim('[') {
		return errors.New("a list is wanted")
	}
	for dec.More() {
		if err := item(); err != nil {
			return err
		}
	}
	_, err = dec.Token()
	return err
}

// str reads one string: a null is none.
func str(dec *json.Decoder, into *string) error {
	t, err := dec.Token()
	if err != nil {
		return err
	}
	s, ok := t.(string)
	if !ok {
		return fmt.Errorf("a string is wanted, not %v", t)
	}
	*into = s
	return nil
}

// words is what go vet is given: the analyzers that run, -<name>=true, and their flags, each in one order.
func (a analyzers) words() []string {
	out := []string{}
	for _, name := range slices.Sorted(slices.Values(a.On)) {
		out = append(out, "-"+name+"=true")
	}
	for _, name := range slices.Sorted(maps.Keys(a.Flags)) {
		out = append(out, "-"+name+"="+a.Flags[name])
	}
	return out
}
