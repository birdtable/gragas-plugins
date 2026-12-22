package workflows

import (
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

var (
	loadersLine = regexp.MustCompile(`(?m)^loaders="([a-z0-9 -]+)"\r?$`)
	loadCall    = regexp.MustCompile(`sh gate/load\.sh((?: [a-z0-9-]+)*)$`)
)

// loadNamesProblems is what is wrong between the loaders of gate/load-plan.sh and the plugins the Taskfile's two
// load tasks name to gate/load.sh: together they are the loaders, each once.
func loadNamesProblems(plan, taskfile string) []string {
	m := loadersLine.FindStringSubmatch(plan)
	if m == nil {
		return []string{"gate/load-plan.sh has no loaders line"}
	}
	var f struct {
		Tasks map[string]struct {
			Cmds []struct {
				Cmd string `yaml:"cmd"`
			} `yaml:"cmds"`
		} `yaml:"tasks"`
	}
	if err := yaml.Unmarshal([]byte(taskfile), &f); err != nil {
		return []string{err.Error()}
	}
	var named []string
	for _, task := range []string{"plugins-load-first", "plugins-load-second"} {
		for _, c := range f.Tasks[task].Cmds {
			if call := loadCall.FindStringSubmatch(c.Cmd); call != nil {
				named = append(named, strings.Fields(call[1])...)
			}
		}
	}
	loaders := strings.Fields(m[1])
	slices.Sort(loaders)
	slices.Sort(named)
	if !slices.Equal(loaders, named) {
		return []string{fmt.Sprintf("the load tasks name %v, the loaders of gate/load-plan.sh are %v", named, loaders)}
	}
	return nil
}

// TestTheLoadTasksNameEveryLoader: a plugin in the loaders that neither load task names is loaded by no job,
// and both jobs are green. Planted failures: each is judged unsound.
func TestTheLoadTasksNameEveryLoader(t *testing.T) {
	t.Parallel()
	plan, taskfile := read(t, "gate/load-plan.sh"), read(t, "Taskfile.yml")
	if got := loadNamesProblems(plan, taskfile); got != nil {
		t.Fatal(got)
	}
	for name, p := range map[string]struct {
		file, from, to string
	}{
		"a fifth loader in the plan alone":  {"plan", `golangci-lint tsc"`, `golangci-lint tsc conftest"`},
		"a fifth name in a task alone":      {"taskfile", "sh gate/load.sh eslint tsc", "sh gate/load.sh eslint tsc conftest"},
		"a loader no task names":            {"taskfile", "sh gate/load.sh eslint tsc", "sh gate/load.sh eslint"},
		"a loader both tasks name":          {"taskfile", "sh gate/load.sh eslint tsc", "sh gate/load.sh eslint tsc ast-grep"},
		"the plan without its loaders line": {"plan", `loaders="`, `others="`},
	} {
		files := map[string]string{"plan": plan, "taskfile": taskfile}
		if n := strings.Count(files[p.file], p.from); n != 1 {
			t.Fatalf("%s: %q stands %d times, not once", name, p.from, n)
		}
		files[p.file] = strings.Replace(files[p.file], p.from, p.to, 1)
		if loadNamesProblems(files["plan"], files["taskfile"]) == nil {
			t.Errorf("%s: judged sound", name)
		}
	}
}
