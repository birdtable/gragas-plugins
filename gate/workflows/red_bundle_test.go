package workflows

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"
)

// redBundleFile is the workflow that writes a new bundle's plugin.wasm, recording and cases onto its red/ branch.
const redBundleFile = ".github/workflows/red-bundle.yml"

// bundlePath is the one shape of path the workflow writes (a bundle's plugin.wasm, or a file under its
// testdata cases or recordings), and the two places that read it (the job that uploads and the job that
// commits) hold it in this form.
const bundlePath = `^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/(plugin\.wasm|testdata/(cases|recordings)/[A-Za-z0-9._/+-]+)$`

// redBundleWasmStep is the write job's step that builds the plugin.wasm of each new bundle that carries none.
const redBundleWasmStep = "build the plugin.wasm of each new bundle that carries none"

// redBundleDefaultBranch is the one value DEFAULT_BRANCH takes: the repository's default branch, never the pushed one.
const redBundleDefaultBranch = "${{ github.event.repository.default_branch }}"

// redBundleScripts is each script a step hands to sh, as `sh <path>`.
var redBundleScripts = regexp.MustCompile(`(?m)(?:^|[\s;&|(])sh\s+(\S+)`)

type redBundleStep struct {
	Name string         `yaml:"name"`
	Uses string         `yaml:"uses"`
	With map[string]any `yaml:"with"`
	Env  map[string]any `yaml:"env"`
	Run  string         `yaml:"run"`
}

type redBundleWorkflow struct {
	On          map[string]any    `yaml:"on"`
	Permissions map[string]string `yaml:"permissions"`
	Jobs        map[string]struct {
		Needs       any               `yaml:"needs"`
		Permissions map[string]string `yaml:"permissions"`
		Steps       []redBundleStep   `yaml:"steps"`
	} `yaml:"jobs"`
}

// redBundleCodeRuns is a program of the branch, or a runtime that would run one: the commit job runs none.
var redBundleCodeRuns = regexp.MustCompile(`(?m)(?:^|[\s;&|(` + "`" + `])(go|sh|bash|node|npm|pnpm|task|make|python3?|\./[^\s]+)(?:\s|$)`)

// TestTheRedBundleWorkflowWritesOnlyANewBundlesAnswers: red-bundle.yml runs on a push to a red/ branch
// alone, in two jobs. The write job reads the repository (contents: read, a checkout that keeps no
// credential, no push, no gh), builds the plugin.wasm of each bundle that carries none and that no RELEASES
// line names, on the branch or the default branch, with the default branch's build script and pinned Go read
// into a folder outside the checkout (and only when the branch pins the same Go), runs the branch's own code,
// and uploads a path only if it is a bundle's plugin.wasm or under its testdata/cases or testdata/recordings,
// refusing any other, a symlink and a path outside the checkout, copying with --no-dereference. The commit
// job alone writes: it runs no program of the branch, takes the artifact as its only input, refuses a path
// of another shape, a bundle the branch's or the default branch's RELEASES records, and a symlink at or on
// the way to a path; it writes a plugin.wasm only where none is, beside a plugin.yaml with one strict
// `wasm: sha256:` line that its sha256 matches, and commits it 100755; it writes to a ref under red/ only and
// pushes to that branch alone. It is the one workflow besides golden-update.yml that names -update, and no
// gate runs it. Risk: the branch's code with a write token, an answer written onto main or a tag, a released
// bundle changed, a wasm built by the branch's own script or Go, a wasm that is not the manifest's, a file of
// the runner copied or written through a link. Planted failures: each is judged unsound.
func TestTheRedBundleWorkflowWritesOnlyANewBundlesAnswers(t *testing.T) {
	t.Parallel()
	text := read(t, redBundleFile)
	for _, p := range redBundleProblems(text) {
		t.Error(p)
	}
	for _, plant := range []struct{ name, old, new string }{
		{"it runs on main", "    branches: ['red/**']\n", "    branches: ['red/**', main]\n"},
		{"it runs by a pull request", "on:\n  push:\n", "on:\n  pull_request:\n  push:\n"},
		{"the workflow's token writes", "\npermissions:\n  contents: read\n\njobs:", "\npermissions:\n  contents: write\n\njobs:"},
		{"the write job's token writes", "    permissions:\n      contents: read\n    defaults:", "    permissions:\n      contents: write\n    defaults:"},
		{"the commit job's token reads", "    permissions:\n      contents: write\n", "    permissions:\n      contents: read\n"},
		{"the commit job gains a permission", "    permissions:\n      contents: write\n", "    permissions:\n      contents: write\n      pull-requests: write\n"},
		{"the write job's checkout keeps its credential", "          fetch-depth: 0\n          persist-credentials: false\n", "          fetch-depth: 0\n          persist-credentials: true\n"},
		{"the write job pushes", "            go test -count=1 -run . \"./plugins/$name\" -update\n", "            go test -count=1 -run . \"./plugins/$name\" -update\n            git push origin HEAD\n"},
		{"the write job runs gh", "            go test -count=1 -run . \"./plugins/$name\" -update\n", "            go test -count=1 -run . \"./plugins/$name\" -update\n            gh pr list\n"},
		{"the write job reads a secret", "          set -eu\n          go_pin=", "          set -eu\n          go_pin=\"${{ secrets.GITHUB_TOKEN }}\"\n          go_pin="},
		{"the commit job runs go", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n          go run ./gate\n"},
		{"the commit job runs a script of the branch", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n", "          [ \"$n\" -gt 0 ] || { echo \"no answer to write\"; exit 0; }\n          sh gate/export.sh\n"},
		{"the commit job pastes an expression", "          set -eu\n          refuse()", "          set -eu\n          echo ${{ github.event.head_commit.message }}\n          refuse()"},
		{"the commit job takes another ref", "            refs/heads/red/?*) ;;\n", "            refs/heads/?*) ;;\n"},
		{"the commit job pushes to another ref", `"$REPO_URL" "HEAD:refs/heads/$BRANCH"`, `"$REPO_URL" "HEAD:refs/heads/main"`},
		{"the commit job forces the push", `push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL"`, `push --force "$REPO_URL"`},
		{"the commit job pushes with no lease", `push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL"`, `push "$REPO_URL"`},
		{"the commit job leases another commit", `--force-with-lease="refs/heads/$BRANCH:$SHA"`, `--force-with-lease="refs/heads/$BRANCH"`},
		{"the commit job does not hold the commit the answers were written at", `[ "$(cat "$in/written-at-commit.txt")" = "$SHA" ] || refuse`, `true || refuse`},
		{"the commit job does not refuse a released bundle", `refuse "$rel is inside $name/v$v, a released bundle, which is never edited"`, `true`},
		{"the commit job writes through a link at the path or above it", `[ ! -L "$p" ] || refuse`, `true || refuse`},
		{"the commit job does not refuse a path of another shape", "refuse \"$rel is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings\"", "true"},
		{"the write job does not refuse a path of another shape", "is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings: it is not copied\"\n              refused=1", "is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings: it is not copied\"\n              refused=0"},
		{"the write job uploads any file of a bundle", `[[ ! "$f" =~ ^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/(plugin\.wasm|`, `[[ ! "$f" =~ ^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/([a-z.]+|`},
		{"the commit job writes any file of a bundle", `[[ ! "$rel" =~ ^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/(plugin\.wasm|`, `[[ ! "$rel" =~ ^plugins/[a-z0-9][a-z0-9-]*/[0-9][0-9A-Za-z.+-]*/([a-z.]+|`},
		// The wasm: built by the default branch's script and Go, for a new bundle that carries none.
		{"the wasm is built by the branch's script", `sh "$trusted/gate/build-wasm.sh"`, `sh gate/build-wasm.sh`},
		{"the wasm is built with the branch's Go", `go_pin=$(cd "$trusted" && sh "$trusted/gate/read-pins.sh" GOTOOLCHAIN)`, `go_pin=$(sh gate/read-pins.sh GOTOOLCHAIN)`},
		{"the build script is taken from the branch", `git show "$main:gate/build-wasm.sh" > "$trusted/gate/build-wasm.sh"`, `cp gate/build-wasm.sh "$trusted/gate/build-wasm.sh"`},
		{"the pins are taken from the branch", `git show "$main:gate/pins.conf" > "$trusted/gate/pins.conf"`, `cp gate/pins.conf "$trusted/gate/pins.conf"`},
		{"the pin reader is taken from the branch", `git show "$main:gate/read-pins.sh" > "$trusted/gate/read-pins.sh"`, `cp gate/read-pins.sh "$trusted/gate/read-pins.sh"`},
		{"the default branch's ledger is taken from the branch", `git show "$main:RELEASES" > "$trusted/RELEASES"`, `cp RELEASES "$trusted/RELEASES"`},
		{"the trusted files are kept in the checkout", `trusted="$RUNNER_TEMP/trusted"`, `trusted="$(pwd)/trusted"`},
		{"the write job's default branch is the pushed one", "          DEFAULT_BRANCH: " + redBundleDefaultBranch + "\n        run: |\n          set -eu\n          main=", "          DEFAULT_BRANCH: ${{ github.ref_name }}\n        run: |\n          set -eu\n          main="},
		{"the write job's default branch is another ref", `main="refs/remotes/origin/$DEFAULT_BRANCH"`, `main="HEAD"`},
		{"the wasm is built whatever Go the branch pins", `if [ "$branch_pin" != "$go_pin" ]; then`, `if false; then`},
		{"a bundle that carries a wasm is built again", `if [ -e "$d/plugin.wasm" ] || [ -L "$d/plugin.wasm" ]; then`, `if false; then`},
		{"a bundle the branch's RELEASES names is built", `if released RELEASES "$name/v$v" || released "$trusted/RELEASES" "$name/v$v"; then`, `if released "$trusted/RELEASES" "$name/v$v"; then`},
		{"a bundle the default branch's RELEASES names is built", `if released RELEASES "$name/v$v" || released "$trusted/RELEASES" "$name/v$v"; then`, `if released RELEASES "$name/v$v"; then`},
		{"the wasm is built by no step of that name", "      - name: " + redBundleWasmStep + "\n", "      - name: build the plugin.wasm later\n"},
		// The commit job's hold on a wasm.
		{"the commit job's default branch is the pushed one", "          TOKEN: ${{ github.token }}\n          DEFAULT_BRANCH: " + redBundleDefaultBranch + "\n", "          TOKEN: ${{ github.token }}\n          DEFAULT_BRANCH: ${{ github.ref_name }}\n"},
		{"the commit job's checkout holds no default branch", "          ref: ${{ github.sha }}\n          # The default branch's RELEASES is read too, so its ref is fetched with the rest.\n          fetch-depth: 0\n", "          ref: ${{ github.sha }}\n"},
		{"the commit job does not read the default branch's RELEASES", `if released "$main_releases" "$name/v$v"; then`, `if false; then`},
		{"the commit job goes on with no default branch's RELEASES", `> "$main_releases" || refuse`, `> "$main_releases" || :`},
		{"the commit job's ledger read can end on SIGPIPE", `released() { [ -f "$1" ] && awk -v t="$2" '!/^#/ && $1 == t { f = 1 } END { exit !f }' "$1"; }` + "\n          # The default", `released() { [ -f "$1" ] && grep -v -E '^(#|$)' "$1" | cut -d' ' -f1 | grep -q -x -F -- "$2"; }` + "\n          # The default"},
		{"the commit job writes a wasm whose digest is not the manifest's", `[ "$got" = "$want" ] || refuse`, `true || refuse`},
		{"the commit job takes a wasm: line of any form", `[[ "$line" =~ $wasm_line ]] || refuse`, `true || refuse`},
		{"the commit job takes the first of two wasm: lines", `{ print k + 0 }' "$dir/plugin.yaml")" = 1 ] || refuse`, `{ print k + 0 }' "$dir/plugin.yaml")" -ge 1 ] || refuse`},
		{"the commit job replaces a committed wasm", `[ ! -e "$rel" ] || refuse`, `true || refuse`},
		{"the commit job reads a manifest through a link", `[ -f "$dir/plugin.yaml" ] && [ ! -L "$dir/plugin.yaml" ] || refuse`, `[ -f "$dir/plugin.yaml" ] || refuse`},
		{"the commit job commits a wasm with no mode", `git update-index --chmod=+x -- "$rel"`, `:`},
		{"the write job copies through a link", "cp --no-dereference --preserve=mode,timestamps -- \"$f\" \"$out/files/$f\"", "cp -p \"$f\" \"$out/files/$f\""},
		{"the write job does not refuse a symlink", `if [ -L "$f" ]; then`, `if false; then`},
		{"the write job does not run the recipe of a new bundle alone", "            if [ -n \"$cases\" ] && [ -n \"$recs\" ]; then\n              continue\n            fi\n", ""},
		{"the write job does not leave a released bundle alone", "            if [ -f RELEASES ] && grep -v -E '^(#|$)' RELEASES | cut -d' ' -f1 | grep -x -F -- \"$name/v$v\" >/dev/null; then\n              continue\n            fi\n", ""},
		{"the commit job checks out a ref of its input", "          ref: ${{ github.sha }}\n          # The default", "          ref: ${{ github.head_ref }}\n          # The default"},
		{"the branch's pin is read from the default branch", `cp -- gate/pins.conf "$trusted/branch/gate/pins.conf"`, `cp -- "$trusted/gate/pins.conf" "$trusted/branch/gate/pins.conf"`},
		{"the branch's pin is read by the branch's reader", `branch_pin=$(cd "$trusted/branch" && sh "$trusted/gate/read-pins.sh" GOTOOLCHAIN)`, `branch_pin=$(sh gate/read-pins.sh GOTOOLCHAIN)`},
		{"the wasm is built from another module", `sh "$trusted/gate/build-wasm.sh" "$top/plugins/$name" "$top/$d/plugin.wasm"`, `sh "$trusted/gate/build-wasm.sh" "$top/$d" "$top/$d/plugin.wasm"`},
	} {
		planted := strings.Replace(text, plant.old, plant.new, 1)
		if planted == text {
			t.Errorf("plant %q: %s holds no %q", plant.name, redBundleFile, plant.old)
			continue
		}
		if len(redBundleProblems(planted)) == 0 {
			t.Errorf("plant %q: judged sound", plant.name)
		}
	}
}

// redBundleProblems is what is wrong with the text of red-bundle.yml.
func redBundleProblems(text string) []string {
	var w redBundleWorkflow
	if err := yaml.Unmarshal([]byte(text), &w); err != nil {
		return []string{err.Error()}
	}
	var out []string
	if keys := slices.Sorted(maps.Keys(w.On)); !slices.Equal(keys, []string{"push"}) {
		out = append(out, "it runs on "+strings.Join(keys, ", ")+", not on a push alone")
	}
	if push, ok := w.On["push"].(map[string]any); !ok || fmt.Sprint(push["branches"]) != "[red/**]" {
		out = append(out, fmt.Sprint("its push names ", w.On["push"], ", not the branches red/** alone"))
	}
	if len(w.Permissions) != 1 || w.Permissions["contents"] != "read" {
		out = append(out, fmt.Sprint("the workflow's permissions are ", w.Permissions, ", not contents: read alone"))
	}
	if keys := slices.Sorted(maps.Keys(w.Jobs)); !slices.Equal(keys, []string{"commit", "write"}) {
		return append(out, "its jobs are "+strings.Join(keys, ", ")+", not write and commit")
	}
	if fmt.Sprint(w.Jobs["commit"].Needs) != "write" {
		out = append(out, "the commit job does not need the write job")
	}
	// The write job: reads, and runs the branch's code with nothing to push with.
	wj := w.Jobs["write"]
	if len(wj.Permissions) != 1 || wj.Permissions["contents"] != "read" {
		out = append(out, fmt.Sprint("job write's permissions are ", wj.Permissions, ", not contents: read alone"))
	}
	for _, s := range wj.Steps {
		out = append(out, redBundleSecretProblems("write", s)...)
		if strings.HasPrefix(s.Uses, "actions/checkout@") && s.With["persist-credentials"] != false {
			out = append(out, "job write's checkout keeps its credential: persist-credentials is not false")
		}
		for _, m := range pushes.FindAllStringSubmatch(s.Run, -1) {
			out = append(out, "job write step "+s.Name+" runs "+m[1])
		}
	}
	// The wasm step: before the recipe, on the default branch's script and pin, read into a folder outside the checkout.
	wasm, recipe := -1, -1
	for i, s := range wj.Steps {
		if s.Name == redBundleWasmStep {
			wasm = i
		}
		if strings.Contains(s.Run, " -update") && recipe < 0 {
			recipe = i
		}
	}
	switch {
	case wasm < 0:
		out = append(out, "job write has no step "+redBundleWasmStep)
	case recipe >= 0 && wasm > recipe:
		out = append(out, "job write builds the plugin.wasm after the recipe that needs it")
	}
	if wasm >= 0 {
		s := wj.Steps[wasm]
		if fmt.Sprint(s.Env["DEFAULT_BRANCH"]) != redBundleDefaultBranch {
			out = append(out, fmt.Sprint("job write's wasm step takes DEFAULT_BRANCH from ", s.Env["DEFAULT_BRANCH"], ", not ", redBundleDefaultBranch))
		}
		for _, m := range redBundleScripts.FindAllStringSubmatch(s.Run, -1) {
			if !strings.HasPrefix(m[1], `"$trusted/gate/`) {
				out = append(out, "job write's wasm step runs sh "+m[1]+", not a script read from the default branch")
			}
		}
		for _, want := range []string{
			`main="refs/remotes/origin/$DEFAULT_BRANCH"`,
			`trusted="$RUNNER_TEMP/trusted"`,
			`git show "$main:gate/build-wasm.sh" > "$trusted/gate/build-wasm.sh"`,
			`git show "$main:gate/read-pins.sh" > "$trusted/gate/read-pins.sh"`,
			`git show "$main:gate/pins.conf" > "$trusted/gate/pins.conf"`,
			`git show "$main:RELEASES" > "$trusted/RELEASES"`,
			`cp -- gate/pins.conf "$trusted/branch/gate/pins.conf"`,
			`go_pin=$(cd "$trusted" && sh "$trusted/gate/read-pins.sh" GOTOOLCHAIN)`,
			`branch_pin=$(cd "$trusted/branch" && sh "$trusted/gate/read-pins.sh" GOTOOLCHAIN)`,
			`released() { [ -f "$1" ] && awk -v t="$2" '!/^#/ && $1 == t { f = 1 } END { exit !f }' "$1"; }`,
			`if [ -e "$d/plugin.wasm" ] || [ -L "$d/plugin.wasm" ]; then`,
			`if released RELEASES "$name/v$v" || released "$trusted/RELEASES" "$name/v$v"; then`,
			"if [ \"$branch_pin\" != \"$go_pin\" ]; then\n",
			`env GO_PIN="$go_pin" sh "$trusted/gate/build-wasm.sh" "$top/plugins/$name" "$top/$d/plugin.wasm"`,
		} {
			if !strings.Contains(s.Run, want) {
				out = append(out, fmt.Sprintf("job write's wasm step does not hold %q", want))
			}
		}
	}
	// The commit job: the one writer, and no program of the branch.
	cj := w.Jobs["commit"]
	if len(cj.Permissions) != 1 || cj.Permissions["contents"] != "write" {
		out = append(out, fmt.Sprint("job commit's permissions are ", cj.Permissions, ", not contents: write alone"))
	}
	for _, s := range cj.Steps {
		out = append(out, redBundleSecretProblems("commit", s)...)
		if strings.HasPrefix(s.Uses, "actions/checkout@") {
			if s.With["persist-credentials"] != false {
				out = append(out, "job commit's checkout keeps its credential: persist-credentials is not false")
			}
			if s.With["ref"] != "${{ github.sha }}" {
				out = append(out, fmt.Sprint("job commit's checkout takes ", s.With["ref"], ", not the pushed commit's github.sha"))
			}
			if fmt.Sprint(s.With["fetch-depth"]) != "0" {
				out = append(out, "job commit's checkout fetches no default branch: fetch-depth is not 0")
			}
		}
		if strings.Contains(s.Run, "git commit") && fmt.Sprint(s.Env["DEFAULT_BRANCH"]) != redBundleDefaultBranch {
			out = append(out, fmt.Sprint("job commit's step takes DEFAULT_BRANCH from ", s.Env["DEFAULT_BRANCH"], ", not ", redBundleDefaultBranch))
		}
		if strings.Contains(s.Run, "${{") {
			out = append(out, "job commit step "+s.Name+" pastes an expression into its script: an input reaches a step through its env alone")
		}
		for _, m := range redBundleCodeRuns.FindAllStringSubmatch(s.Run, -1) {
			out = append(out, "job commit step "+s.Name+" runs "+m[1]+": this job runs no program of the branch")
		}
	}
	// What the commit step holds: the ref, the commit, the shape of a path, a released bundle, no link, one push.
	commit := ""
	for _, s := range cj.Steps {
		if strings.Contains(s.Run, "git commit") {
			commit = s.Run
		}
	}
	for _, want := range []string{
		"refs/heads/red/?*) ;;",
		`[ "$REF" = "refs/heads/$BRANCH" ] || refuse`,
		`[ "$(cat "$in/written-at-commit.txt")" = "$SHA" ] || refuse`,
		`released() { [ -f "$1" ] && awk -v t="$2" '!/^#/ && $1 == t { f = 1 } END { exit !f }' "$1"; }`,
		`git show "refs/remotes/origin/$DEFAULT_BRANCH:RELEASES" > "$main_releases" || refuse`,
		`if released RELEASES "$name/v$v"; then`,
		`a released bundle, which is never edited`,
		`if released "$main_releases" "$name/v$v"; then`,
		`refuse "$rel is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings"`,
		`[ -f "$f" ] && [ ! -L "$f" ] || refuse`,
		"while [ \"$p\" != . ]; do\n",
		`[ ! -L "$p" ] || refuse`,
		`[ -f "$dir/plugin.yaml" ] && [ ! -L "$dir/plugin.yaml" ] || refuse`,
		`[ ! -e "$rel" ] || refuse`,
		`[ "$(awk '/^wasm:/ { k++ } END { print k + 0 }' "$dir/plugin.yaml")" = 1 ] || refuse`,
		`wasm_line='^wasm: sha256:([0-9a-f]{64})$'`,
		`[[ "$line" =~ $wasm_line ]] || refuse`,
		`[ "$got" = "$want" ] || refuse`,
		`git update-index --chmod=+x -- "$rel"`,
		`push --force-with-lease="refs/heads/$BRANCH:$SHA" "$REPO_URL" "HEAD:refs/heads/$BRANCH"`,
		bundlePath,
	} {
		if !strings.Contains(commit, want) {
			out = append(out, fmt.Sprintf("job commit's step does not hold %q", want))
		}
	}
	if strings.Contains(commit, "--force ") || strings.Contains(commit, "push -f") || strings.Contains(commit, "--force=") {
		out = append(out, "job commit forces its push")
	}
	if n := strings.Count(commit, "git -c") + strings.Count(commit, " push "); n != 2 {
		out = append(out, "job commit does not push exactly once, to the branch")
	}
	// What the write job holds: the path shape, no link, the RELEASES and the new-bundle conditions.
	up := ""
	for _, s := range wj.Steps {
		up += s.Run + "\n"
	}
	for _, want := range []string{
		bundlePath,
		`if [ -L "$f" ]; then`,
		`if [ "$(realpath -m -- "$f")" != "$top/$f" ]; then`,
		"cp --no-dereference ",
		"is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings: it is not copied\"\n    refused=1",
		"refused=1",
		`grep -x -F -- "$name/v$v" >/dev/null`,
		`if [ -n "$cases" ] && [ -n "$recs" ]; then`,
		"go test -count=1 -run . \"./plugins/$name\" -update",
	} {
		if !strings.Contains(up, want) {
			out = append(out, fmt.Sprintf("job write does not hold %q", want))
		}
	}
	return out
}

// redBundleSecretProblems is what is wrong with a step that takes a secret: none does, and a job's
// token reaches a step by github.token in its env alone, in the commit job.
func redBundleSecretProblems(job string, s redBundleStep) []string {
	var out []string
	for k, v := range s.Env {
		vs, _ := v.(string)
		if strings.Contains(vs, "secrets.") {
			out = append(out, "job "+job+" step "+s.Name+" reads a secret into "+k)
		}
		if job == "write" && strings.Contains(vs, "github.token") {
			out = append(out, "job write step "+s.Name+" reads the token into "+k)
		}
	}
	for _, v := range s.With {
		if vs, ok := v.(string); ok && strings.Contains(vs, "secrets.") {
			out = append(out, "job "+job+" step "+s.Name+" hands an action a secret")
		}
	}
	if strings.Contains(s.Run, "secrets.") {
		out = append(out, "job "+job+" step "+s.Name+" names a secret in its script")
	}
	return out
}

// redBundleFinds are the two lines of the write step that look for a bundle's cases and recordings.
var redBundleFinds = regexp.MustCompile(`(?m)^\s*(?:cases|recs)=\$\(find .*\)$`)

// TestTheRedBundleStepSurvivesABundleWithNoCasesOrRecordings: the write step runs under bash -e -o pipefail,
// and a new bundle has no testdata/cases and no testdata/recordings folder, so a find that names one exits 1.
// With no `|| true` in the substitution the step ended there with no message, before the recipe ran, on every
// new bundle. The test runs the two lines the step has, in that shell, on a bundle with neither folder, with
// only cases, and with only recordings; each must come out with the empty or the found name and no failure.
// Planted failure: the two lines as they were, with no `|| true`, fail on a bundle with neither folder.
func TestTheRedBundleStepSurvivesABundleWithNoCasesOrRecordings(t *testing.T) {
	t.Parallel()
	lines := redBundleFinds.FindAllString(read(t, redBundleFile), -1)
	if len(lines) != 2 {
		t.Fatalf("%s holds %d lines that look for cases or recordings, not 2", redBundleFile, len(lines))
	}
	// The guard is on those two lines and nowhere else: a third `|| true` would hide a failure the test does not run.
	if n := strings.Count(read(t, redBundleFile), "|| true"); n != 2 {
		t.Fatalf("%s holds %d `|| true`, not the 2 on the lines that look for cases and recordings", redBundleFile, n)
	}
	run := func(t *testing.T, finds []string, have ...string) (string, error) {
		t.Helper()
		top := t.TempDir()
		d := filepath.Join(top, "plugins", "fixture", "0.0.1") + "/"
		for _, f := range have {
			if err := os.MkdirAll(filepath.Join(d, filepath.Dir(f)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(d, f), []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		// Quoted, and in the slash form, so a path with a space or a Windows path's backslashes reaches bash whole.
		script := "d='" + filepath.ToSlash(d) + "'\n" + strings.Join(finds, "\n") + "\nprintf 'cases=[%s] recs=[%s]' \"${cases:-}\" \"${recs:-}\"\n"
		out, err := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", script).CombinedOutput()
		return string(out), err
	}
	for _, c := range []struct {
		name string
		have []string
		want string
	}{
		{"neither folder", nil, "cases=[] recs=[]"},
		{"only cases", []string{"testdata/cases/1-plan/request.json"}, "recs=[]"},
		{"only recordings", []string{"testdata/recordings/1.0.0/run.json"}, "cases=[] recs=["},
	} {
		t.Run(c.name, func(t *testing.T) {
			out, err := run(t, lines, c.have...)
			if err != nil {
				t.Fatalf("the step's lines failed on a bundle with %s: %v: %s", c.name, err, out)
			}
			if !strings.Contains(out, c.want) {
				t.Fatalf("on a bundle with %s the lines gave %q, which holds no %q", c.name, out, c.want)
			}
		})
	}
	t.Run("planted: the lines with no || true", func(t *testing.T) {
		var bare []string
		for _, l := range lines {
			bare = append(bare, strings.Replace(l, " || true)", ")", 1))
		}
		if slices.Equal(bare, lines) {
			t.Fatal("the lines hold no `|| true` to take out")
		}
		if out, err := run(t, bare); err == nil {
			t.Fatalf("the lines with no || true came through on a bundle with neither folder: %s", out)
		}
	})
}

// redBundleCommitRun is the script of the commit job's step that commits, as the runner gets it.
func redBundleCommitRun(t *testing.T) string {
	t.Helper()
	var w redBundleWorkflow
	if err := yaml.Unmarshal([]byte(read(t, redBundleFile)), &w); err != nil {
		t.Fatal(err)
	}
	for _, s := range w.Jobs["commit"].Steps {
		if strings.Contains(s.Run, "git commit") {
			return s.Run
		}
	}
	t.Fatalf("%s has no commit job step that commits", redBundleFile)
	return ""
}

// TestTheRedBundleCommitStepHoldsAWasmToItsManifest runs the commit job's step, as the runner runs it (bash
// -e -o pipefail), on a fixture: a bare origin whose default branch holds RELEASES, and a red/ branch that adds
// a bundle whose plugin.yaml names the sha256 of a fixture wasm. A plugin.wasm with that digest is pushed to
// the branch, as the bytes uploaded and with mode 100755. Refused, with origin's branch left at the commit the
// run began at: a wasm whose digest is not the manifest's, a bundle that only the default branch's RELEASES
// names, a plugin.wasm the commit already holds, and a path that is neither a wasm nor under testdata. Risk:
// the checks that read in the step's text and hold nothing when run. Planted failures: with each check taken
// out of the script, its case is pushed.
func TestTheRedBundleCommitStepHoldsAWasmToItsManifest(t *testing.T) {
	t.Parallel()
	script := redBundleCommitRun(t)
	wasm := []byte("\x00asm\x01\x00\x00\x00 a fixture module")
	digest := sha256.Sum256(wasm)
	sum := hex.EncodeToString(digest[:])
	const (
		branch = "red/fixture"
		bundle = "plugins/new/0.1.0"
	)
	type fixture struct {
		releasedOnMain bool   // the default branch's RELEASES names the new bundle, after the branch began
		wasmAtSHA      bool   // the branch's commit already holds the bundle's plugin.wasm
		upload         string // the path uploaded, under the bundle
		bytes          []byte // what is uploaded
	}
	type result struct {
		out, sha, head, origin string
		err                    error
	}
	run := func(t *testing.T, script string, f fixture) result {
		t.Helper()
		dir := t.TempDir()
		empty := filepath.Join(dir, "gitconfig")
		if err := os.WriteFile(empty, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		var env []string
		for _, kv := range os.Environ() {
			if !strings.HasPrefix(strings.ToUpper(kv), "GIT_") {
				env = append(env, kv)
			}
		}
		env = append(env, "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+empty,
			"GIT_AUTHOR_NAME=fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid",
			"GIT_COMMITTER_NAME=fixture", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
		git := func(in string, args ...string) string {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = in
			cmd.Env = env
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("git %s: %v: %s", strings.Join(args, " "), err, out)
			}
			return strings.TrimSpace(string(out))
		}
		write := func(path, text string) {
			t.Helper()
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		origin := filepath.ToSlash(filepath.Join(dir, "origin.git"))
		work := filepath.Join(dir, "work")
		git(dir, "init", "-q", "--bare", "-b", "main", origin)
		git(dir, "init", "-q", "-b", "main", work)
		git(work, "remote", "add", "origin", origin)
		write(filepath.Join(work, "RELEASES"), "# name/vversion sha256\nrel/v1.0.0 "+strings.Repeat("0", 64)+"\n")
		write(filepath.Join(work, "plugins", "rel", "1.0.0", "plugin.yaml"), "name: rel\nversion: 1.0.0\nwasm: sha256:"+strings.Repeat("0", 64)+"\n")
		git(work, "add", "RELEASES", "plugins")
		git(work, "commit", "-q", "-m", "main")
		git(work, "push", "-q", "origin", "main")
		git(work, "switch", "-q", "-c", branch)
		write(filepath.Join(work, filepath.FromSlash(bundle), "plugin.yaml"), "name: new\nversion: 0.1.0\nwasm: sha256:"+sum+"\n")
		if f.wasmAtSHA {
			// A stale wasm: so with the check taken out, the upload changes it and the commit has something to hold.
			if err := os.WriteFile(filepath.Join(work, filepath.FromSlash(bundle), "plugin.wasm"), []byte("stale"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		git(work, "add", "plugins")
		git(work, "commit", "-q", "-m", "a new bundle")
		git(work, "push", "-q", "origin", branch)
		sha := git(work, "rev-parse", "HEAD")
		if f.releasedOnMain {
			git(work, "switch", "-q", "main")
			write(filepath.Join(work, "RELEASES"), "# name/vversion sha256\nrel/v1.0.0 "+strings.Repeat("0", 64)+"\nnew/v0.1.0 "+sum+"\n")
			git(work, "add", "RELEASES")
			git(work, "commit", "-q", "-m", "release new/v0.1.0")
			git(work, "push", "-q", "origin", "main")
		}
		git(work, "fetch", "-q", "origin")
		git(work, "switch", "-q", "--detach", sha)
		runner := filepath.Join(dir, "runner")
		write(filepath.Join(runner, "answers", "written-at-commit.txt"), sha+"\n")
		if err := os.MkdirAll(filepath.Join(runner, "answers", "files", filepath.FromSlash(bundle)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(runner, "answers", "files", filepath.FromSlash(bundle), f.upload), f.bytes, 0o644); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "--noprofile", "--norc", "-e", "-o", "pipefail", "-c", script)
		cmd.Dir = work
		cmd.Env = append(env, "BRANCH="+branch, "REF=refs/heads/"+branch, "SHA="+sha, "REPO_URL="+origin,
			"TOKEN=fixture", "DEFAULT_BRANCH=main", "RUNNER_TEMP="+filepath.ToSlash(runner))
		out, err := cmd.CombinedOutput()
		return result{out: string(out), sha: sha, origin: origin, head: git(dir, "--git-dir="+origin, "rev-parse", "refs/heads/"+branch), err: err}
	}

	t.Run("a new bundle's wasm with the manifest's digest is pushed", func(t *testing.T) {
		t.Parallel()
		r := run(t, script, fixture{upload: "plugin.wasm", bytes: wasm})
		if r.err != nil {
			t.Fatalf("the step failed: %v: %s", r.err, r.out)
		}
		if r.head == r.sha {
			t.Fatalf("origin's %s is still %s: nothing was pushed: %s", branch, r.sha, r.out)
		}
		cmd := exec.Command("git", "--git-dir="+r.origin, "ls-tree", r.head, bundle+"/plugin.wasm")
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
		ls, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(ls), "100755 blob ") {
			t.Fatalf("the pushed plugin.wasm is %q, not mode 100755", ls)
		}
		cmd = exec.Command("git", "--git-dir="+r.origin, "cat-file", "blob", r.head+":"+bundle+"/plugin.wasm")
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1")
		got, err := cmd.Output()
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != string(wasm) {
			t.Fatalf("the pushed plugin.wasm is %q, not the %q uploaded", got, wasm)
		}
	})

	for _, c := range []struct {
		name     string
		f        fixture
		refusal  string
		old, new string // the check in the script, and the script with it taken out
	}{
		{
			"a wasm whose digest is not the manifest's",
			fixture{upload: "plugin.wasm", bytes: append(slices.Clone(wasm), '!')},
			"and the wasm: line of " + bundle + "/plugin.yaml is sha256:" + sum,
			`[ "$got" = "$want" ] || refuse`, `true || refuse`,
		},
		{
			"a bundle that only the default branch's RELEASES names",
			fixture{releasedOnMain: true, upload: "plugin.wasm", bytes: wasm},
			"which the RELEASES of main names",
			`if released "$main_releases" "$name/v$v"; then`, `if false; then`,
		},
		{
			"a plugin.wasm the commit already holds",
			fixture{wasmAtSHA: true, upload: "plugin.wasm", bytes: wasm},
			"is already at",
			`[ ! -e "$rel" ] || refuse`, `true || refuse`,
		},
		{
			"a path that is neither a wasm nor under testdata",
			fixture{upload: "plugin.yaml", bytes: []byte("name: new\nversion: 0.1.0\nwasm: sha256:" + strings.Repeat("1", 64) + "\n")},
			"is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings",
			`refuse "$rel is not a bundle's plugin.wasm or under its testdata/cases or testdata/recordings"`, `true`,
		},
	} {
		t.Run(c.name+" is refused", func(t *testing.T) {
			t.Parallel()
			r := run(t, script, c.f)
			if r.err == nil {
				t.Fatalf("the step passed: %s", r.out)
			}
			if !strings.Contains(r.out, c.refusal) {
				t.Fatalf("the step failed with %q, which holds no %q", r.out, c.refusal)
			}
			if r.head != r.sha {
				t.Fatalf("origin's %s moved from %s to %s", branch, r.sha, r.head)
			}
		})
		t.Run("planted: "+c.name+" with its check taken out is pushed", func(t *testing.T) {
			t.Parallel()
			planted := strings.Replace(script, c.old, c.new, 1)
			if planted == script {
				t.Fatalf("the step holds no %q", c.old)
			}
			r := run(t, planted, c.f)
			if r.err != nil || r.head == r.sha {
				t.Fatalf("with %q taken out the fixture is still refused (%v), so the case does not reach that check: %s", c.old, r.err, r.out)
			}
		})
	}
}
