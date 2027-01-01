package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/birdtable/go-files/confine"
)

var digestLine = regexp.MustCompile(`--digest (sha256:[0-9a-f]{64}) --apply`)

// execute runs name in dir on stdin, with env as its whole environment, nil for the job's own. Joined,
// out holds both outputs in the order written; else it is stdout, and errs takes stderr.
func execute(dir string, env []string, stdin []byte, joined bool, name string, args ...string) (out, errs []byte, err error) {
	c := exec.Command(name, args...)
	c.Dir = dir
	c.Env = env
	c.Stdin = bytes.NewReader(stdin)
	if joined {
		out, err = c.CombinedOutput()
		return out, nil, err
	}
	var apart bytes.Buffer
	c.Stderr = &apart
	out, err = c.Output()
	return out, apart.Bytes(), err
}

// piped runs a command on stdin and returns its two outputs apart, with its exit code; one that ran and
// ended is no error.
func piped(dir string, env []string, stdin []byte, name string, args ...string) (stdout, stderr []byte, exit int, err error) {
	stdout, stderr, err = execute(dir, env, stdin, false, name, args...)
	var ended *exec.ExitError
	if errors.As(err, &ended) && ended.Exited() {
		return stdout, stderr, ended.ExitCode(), nil
	}
	return stdout, stderr, 0, err
}

// run runs a program in dir with env over the process's own, and returns what it printed.
func run(dir string, env []string, name string, args ...string) (string, error) {
	out, _, err := execute(dir, append(os.Environ(), env...), nil, true, name, args...)
	fmt.Printf("record: %s %s\n%s", filepath.Base(name), strings.Join(args, " "), out)
	if err != nil {
		return string(out), fmt.Errorf("%s %s: %w", filepath.Base(name), strings.Join(args, " "), err)
	}
	return string(out), nil
}

// pinOf reads one line of gate/pins.conf through the reader every gate uses.
func pinOf(root, name string) (string, error) {
	out, _, err := execute(root, nil, nil, false, "sh", "gate/read-pins.sh", name)
	return strings.TrimSpace(string(out)), err
}

// install places the pinned tool in bin and returns its path. bin lies outside the project the run works
// in, since gragas refuses a tool found below it.
func install(root, bin string, p plan) (string, error) {
	program := filepath.Join(bin, p.Calls.Tool)
	if p.Pin.Npm {
		// The settings name the program in a folder outside the project.
		dir := filepath.Join(bin, "npm")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		return filepath.Join(dir, "node_modules", ".bin", p.Calls.Tool), npmInstall(root, dir, p.Calls.Tool)
	}
	if !p.Pin.Row {
		mod := filepath.Join(root, "tools", p.Calls.Tool+".mod")
		// -modfile names another file in place of a go.mod that must be there, so the build has a folder of
		// its own with one.
		build := filepath.Join(bin, "..", "build")
		if err := os.MkdirAll(build, 0o700); err != nil {
			return "", err
		}
		if err := os.WriteFile(filepath.Join(build, "go.mod"), []byte("module tools\n"), 0o600); err != nil {
			return "", err
		}
		// -mod=readonly holds the sum file as the digest: a module off it is refused, never rewritten.
		args := append([]string{"build", "-modfile=" + mod}, p.Flags...)
		_, err := run(build, []string{"GOWORK=off", "GOFLAGS=-mod=readonly"}, "go", append(args, "-o", program, p.Pin.Package)...)
		return program, err
	}
	goenv, err := run(root, nil, "go", "env", "GOOS", "GOARCH")
	if err != nil {
		return "", err
	}
	_, err = run(root, nil, "sh", "gate/hatch.sh", "tools", "fetch", "-C", ".", "--pins", "tools.yaml",
		"--bin", bin, "--platform", strings.Join(strings.Fields(goenv), "/"), p.Calls.Tool)
	return program, err
}

// placeForTests places a tool's row in root's .tools/bin, where the plugin's tests look for it, the way CI
// does before them: by the sha256 of the archive and of the program. It returns what the fetch printed.
func placeForTests(root, tool string) (string, error) {
	return run(root, nil, "sh", "gate/ci-prepare.sh", tool)
}

// npmInstall installs tools/<tool>/'s lock into dir: exactly its packages, each held to its integrity, and
// no install script run.
func npmInstall(root, dir, tool string) error {
	for _, f := range []string{"package.json", "package-lock.json"} {
		if _, err := copyFile(filepath.Join(root, "tools", tool, f), filepath.Join(dir, f)); err != nil {
			return err
		}
	}
	_, err := run(dir, nil, "npm", "ci", "--ignore-scripts", "--no-audit", "--no-fund", "--registry="+registry)
	return err
}

// ownNode copies the node on the PATH, the one the job set up, into a folder of this run and returns that
// folder. gragas leaves out of a run's PATH every folder another account could write to, silently, and a
// hosted runner's tool folders are such folders.
func ownNode(bin string) (string, error) {
	found, err := exec.LookPath("node")
	if err != nil {
		return "", err
	}
	// The copy keeps the name's ending: some systems start a program by it alone.
	ending := filepath.Ext(found)
	if found, err = filepath.EvalSymlinks(found); err != nil {
		return "", err
	}
	dir := filepath.Join(bin, "node")
	to := filepath.Join(dir, "node"+ending)
	if _, err := copyFile(found, to); err != nil {
		return "", err
	}
	return dir, os.Chmod(to, 0o700)
}

// hosted refuses anywhere but on a GitHub-hosted runner, as gate/load.sh does.
func hosted() error {
	if os.Getenv("GITHUB_ACTIONS") != "true" || os.Getenv("RUNNER_ENVIRONMENT") != "github-hosted" {
		return errors.New("refused: this approves a plugin or resolves packages, so it runs on a GitHub-hosted runner alone")
	}
	return nil
}

// record runs the whole of it: the plan, the pinned tool and gragas, a throwaway project, the record
// calls, the cases, and the answers copied to out. It approves the plugin it records, so it first refuses
// anywhere but on a GitHub-hosted runner.
func record(dir, plugin, out string) error {
	if err := hosted(); err != nil {
		return err
	}
	root, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	p, err := readPlan(root, plugin)
	if err != nil {
		return err
	}
	if err := refuseHeld(filepath.Join(root, filepath.FromSlash(p.Bundle), "testdata", "recordings")); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp("", "plugin-record-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	if tmp, err = confine.Final(tmp); err != nil {
		return err
	}
	bin, work, state := filepath.Join(tmp, "bin"), filepath.Join(tmp, "work"), filepath.Join(tmp, "state")
	for _, d := range []string{bin, work, state} {
		if err := os.Mkdir(d, 0o700); err != nil {
			return err
		}
	}
	tool, err := install(root, bin, p)
	if err != nil {
		return err
	}
	gragas, err := buildGragas(root, bin)
	if err != nil {
		return err
	}
	bundle := filepath.Join(root, filepath.FromSlash(p.Bundle))
	env, err := setUp(root, bin, work, state, bundle, bundle, p, tool, gragas)
	if err != nil {
		return err
	}
	err = recordCalls(filepath.Join(bundle, "testdata", "recordings"), p.Calls.Calls, func(c call) error {
		return inFolder(work, bundle, p, c, func() error {
			_, err := run(work, env, gragas, append(recordArgs(bundle, c), "--apply")...)
			return err
		})
	})
	if err != nil {
		return err
	}
	// The plugin's tests run the real tool from .tools/bin, so its row is placed there first.
	if p.Pin.Row {
		if _, err := placeForTests(root, p.Calls.Tool); err != nil {
			return err
		}
	}
	// The cases are the plugin's own answers over the recordings, written by its tests.
	if _, err := run(root, nil, "go", "test", "-count=1", "-run", ".", "./plugins/"+p.Name, "-update"); err != nil {
		return err
	}
	return collect(root, p.Bundle, out)
}

// recordArgs is the gragas command of one call over the bundle's folder, with no --apply.
func recordArgs(bundle string, c call) []string {
	args := []string{"plugin", "record", bundle, "--op", c.Op}
	if c.Case > 0 {
		args = append(args, "--case", strconv.Itoa(c.Case))
	}
	for _, f := range c.Config {
		args = append(args, "--config", f)
	}
	for _, f := range c.Fixtures {
		args = append(args, "--fixture", f)
	}
	return args
}

// setUp makes work the throwaway project of the bundle's inputs, and installs and approves the bundle at
// installed in the state folder. It returns the environment every run of gragas in work takes.
func setUp(root, bin, work, state, bundle, installed string, p plan, tool, gragas string) ([]string, error) {
	if err := lay(root, work, bundle, p, tool); err != nil {
		return nil, err
	}
	env := []string{
		"GRAGAS_CONFIG=" + filepath.Join(work, "settings.json"), "XDG_STATE_HOME=" + state,
		"GIT_AUTHOR_NAME=plugin-record", "GIT_AUTHOR_EMAIL=plugin-record@users.noreply.github.com",
		"GIT_COMMITTER_NAME=plugin-record", "GIT_COMMITTER_EMAIL=plugin-record@users.noreply.github.com",
	}
	if p.Pin.Npm {
		path, err := ownNode(bin)
		if err != nil {
			return nil, err
		}
		env = append(env, "PATH="+path+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	if _, err := run(work, env, "git", "init", "-q"); err != nil {
		return nil, err
	}
	ref := p.Name + "@" + p.Version
	if _, err := run(work, env, gragas, "plugin", "add", installed, "--apply"); err != nil {
		return nil, err
	}
	// The dry run prints the installed bundle's digest on its apply line, which approve then records.
	shown, _ := run(work, env, gragas, "plugin", "approve", ref)
	digest := digestLine.FindStringSubmatch(shown)
	if digest == nil {
		return nil, errors.New("plugin approve showed no digest to approve")
	}
	if _, err := run(work, env, gragas, "plugin", "approve", ref, "--digest", digest[1], "--apply"); err != nil {
		return nil, err
	}
	return env, nil
}

// buildGragas builds the gragas of gate/pins.conf, as the plugins member does.
func buildGragas(root, bin string) (string, error) {
	commit, err := pinOf(root, "GRAGAS_PIN")
	if err != nil {
		return "", err
	}
	_, err = run(root, []string{"GOWORK=off", "GOFLAGS=-mod=mod", "GOPRIVATE=github.com/birdtable", "GOBIN=" + bin},
		"go", "install", "github.com/birdtable/gragas/cmd/gragas@"+commit)
	return filepath.Join(bin, "gragas"), err
}

// lay fills work: first the tool's packages, since a config that loads code (ESLint's) imports from the
// project's own node_modules, then the project's files, so an input package.json stands over the one npm ci
// read.
func lay(root, work, bundle string, p plan, tool string) error {
	if p.Pin.Npm {
		if err := npmInstall(root, work, p.Calls.Tool); err != nil {
			return err
		}
	}
	return project(work, bundle, p, tool)
}

// project makes work the throwaway project: the inputs, the bundle's config and fixtures, and the
// settings that name git and the tool, written so only this account can change them.
func project(work, bundle string, p plan, tool string) error {
	from := filepath.Join(bundle, "testdata", "record")
	for _, f := range p.Inputs {
		b, err := readInput(filepath.Join(from, filepath.FromSlash(f)))
		if err != nil {
			return err
		}
		to := filepath.Join(work, filepath.FromSlash(f))
		if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
			return err
		}
		if err := os.WriteFile(to, b, 0o600); err != nil {
			return err
		}
	}
	git, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	if git, err = filepath.EvalSymlinks(git); err != nil {
		return err
	}
	settings, err := json.Marshal(map[string]any{
		"version":    1,
		"programs":   map[string]string{"git": git},
		"sandbox":    "netblock",
		"tool-paths": map[string]map[string]string{work: {p.Calls.Tool + "@" + p.Calls.Version: tool}},
	})
	if err != nil {
		return err
	}
	// The last write, so no input of the branch's can stand in for the settings.
	name := filepath.Join(work, "settings.json")
	if _, err := os.Lstat(name); err == nil {
		return errors.New("testdata/record/settings.json is the job's own name")
	}
	return os.WriteFile(name, settings, 0o600)
}

// readInput reads an input, under its own name or the planted one.
func readInput(src string) ([]byte, error) {
	b, err := os.ReadFile(src)
	if errors.Is(err, fs.ErrNotExist) {
		return os.ReadFile(src + planted)
	}
	return b, err
}

// inFolder runs do with the files of the call's folder at the project's root, and takes them away again, so
// that the next call does not see them. A file that would land on one the project holds is refused.
func inFolder(work, bundle string, p plan, c call, do func() error) (err error) {
	var made []string // what this call added, folders before what lies in them
	defer func() {
		for _, m := range slices.Backward(made) {
			info, e := os.Lstat(m)
			if e == nil {
				// A folder the tool left a file of its own in stays.
				if e = os.Remove(m); info.IsDir() {
					e = nil
				}
			}
			if !errors.Is(e, fs.ErrNotExist) {
				err = errors.Join(err, e)
			}
		}
	}()
	for _, name := range p.Folders[c.Folder] {
		b, err := readInput(filepath.Join(bundle, "testdata", "record", c.Folder, filepath.FromSlash(name)))
		if err != nil {
			return err
		}
		to := work
		parts := strings.Split(name, "/")
		for _, part := range parts[:len(parts)-1] {
			to = filepath.Join(to, part)
			switch err := os.Mkdir(to, 0o700); {
			case err == nil:
				made = append(made, to)
			case !errors.Is(err, fs.ErrExist):
				return err
			}
		}
		to = filepath.Join(to, parts[len(parts)-1])
		f, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if err != nil {
			return fmt.Errorf("testdata/record/%s/%s: %w", c.Folder, name, err)
		}
		made = append(made, to)
		_, err = f.Write(b)
		if err := errors.Join(err, f.Close()); err != nil {
			return err
		}
	}
	return do()
}

// collect copies the cases and the recordings the run changed or made to out, with a SHA256SUMS file.
// A change anywhere else in the tree is refused by its path.
func collect(root, bundle, out string) error {
	c := exec.Command("git", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	c.Dir = root
	status, err := c.Output()
	if err != nil {
		return err
	}
	var files, other []string
	for _, entry := range strings.Split(string(status), "\x00") {
		if len(entry) < 4 {
			continue
		}
		f := entry[3:]
		if !strings.HasPrefix(f, bundle+"/testdata/cases/") && !strings.HasPrefix(f, bundle+"/testdata/recordings/") {
			other = append(other, f)
			continue
		}
		files = append(files, f)
	}
	if len(other) > 0 {
		return fmt.Errorf("the run changed files outside the cases and the recordings: %s", strings.Join(other, ", "))
	}
	if len(files) == 0 {
		return errors.New("the run wrote no case and no recording")
	}
	slices.Sort(files)
	var sums strings.Builder
	for _, f := range files {
		sum, err := copyFile(filepath.Join(root, filepath.FromSlash(f)), filepath.Join(out, "files", filepath.FromSlash(f)))
		if err != nil {
			return err
		}
		fmt.Fprintf(&sums, "%x  %s\n", sum, path.Join("files", f))
	}
	return os.WriteFile(filepath.Join(out, "SHA256SUMS"), []byte(sums.String()), 0o600)
}

// copyFile copies one regular file and returns the sha256 of what it wrote.
func copyFile(from, to string) (_ []byte, err error) {
	info, err := os.Lstat(from)
	if err != nil {
		return nil, fmt.Errorf("%s: %w (a removed answer is not carried)", from, err)
	}
	if info.Mode()&fs.ModeType != 0 {
		return nil, fmt.Errorf("%s is not a regular file", from)
	}
	in, err := os.Open(from)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	if err := os.MkdirAll(filepath.Dir(to), 0o700); err != nil {
		return nil, err
	}
	w, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, w.Close()) }()
	h := sha256.New()
	_, err = io.Copy(io.MultiWriter(w, h), in)
	return h.Sum(nil), err
}
