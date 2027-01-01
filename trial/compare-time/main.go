// Command compare-time times build of golangci-lint's module over a large made-up config, in ASCII and with one é,
// with wazero's compiler and with its interpreter. A trial, not to land.
//
// The runtime is set up as gragas's host sets it up at the pin in gate/pins.conf (internal/host/plugin): the core
// features, the memory pages, the end with the context, two compile workers, the allocator and a listener on every
// function, which both engines pay for at each call.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// shipped is the digest of the only module the trial times.
const shipped = "bb6b49436ae1f27d7dab7eff4f3eea469bb668d3185489baa95e64754d58c55c"

// firstRow is the package of the first made-up row, which a built file with the project's own rows holds.
const firstRow = "example.test/widget/part00000"

// gragas's limits of one call. The time limit is only said here, not held: the trial times a call past it too.
const (
	timeLimit   = 30 * time.Second
	memoryLimit = 256 << 20
	callFrames  = 2000
)

func main() {
	module := flag.String("module", "", "the built plugin.wasm")
	size := flag.Int("kib", 360, "the size of the made-up project file, in KiB")
	runs := flag.Int("runs", 3, "the calls timed in each engine")
	flag.Parse()
	if err := trial(*module, *size<<10, *runs); err != nil {
		fmt.Fprintln(os.Stderr, "compare-time:", err)
		os.Exit(1)
	}
}

func trial(module string, size, runs int) error {
	wasm, err := os.ReadFile(module)
	if err != nil {
		return err
	}
	digest := fmt.Sprintf("%x", sha256.Sum256(wasm))
	fmt.Printf("module %s sha256 %s\n", module, digest)
	if digest != shipped {
		return fmt.Errorf("the module is not the one to time, which has sha256 %s", shipped)
	}
	for _, c := range []struct{ name, mark string }{{"ascii", ""}, {"one é", ", é"}} {
		in, err := request(size, c.mark)
		if err != nil {
			return err
		}
		fmt.Printf("%s: request %d bytes, sha256 %x\n", c.name, len(in), sha256.Sum256(in))
		for _, e := range []struct {
			name   string
			config wazero.RuntimeConfig
		}{
			{"compiled", wazero.NewRuntimeConfigCompiler()},
			{"interpreted", wazero.NewRuntimeConfigInterpreter()},
		} {
			name := c.name + ", " + e.name
			if err := timed(name, e.config, wasm, in, c.mark, runs); err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
		}
	}
	return nil
}

// request is a build with a project file of at least size bytes, depguard rows but for one number of funlen that
// differs from its entry's. mark ends the first row's desc and no other.
func request(size int, mark string) ([]byte, error) {
	var own strings.Builder
	own.WriteString("linters:\n  settings:\n    funlen:\n      lines: 500\n    depguard:\n      rules:\n        widgets:\n          deny:\n")
	for i := 0; own.Len() < size; i++ {
		end := ""
		if i == 0 {
			end = mark
		}
		fmt.Fprintf(&own, "            - pkg: example.test/widget/part%05d\n              desc: a made-up part, take the sprocket instead%s\n", i, end)
	}
	type object = map[string]any
	file := func(path, text string) object { return object{"path": path, "data": object{"text": text}} }
	return json.Marshal(object{"contract": 4, "features": []string{}, "op": "build", "body": object{
		"tool_version": "2.15.0",
		"version_from": "installed",
		"inputs":       []object{file("settings.yml", "{}\n")},
		"places":       object{},
		"packages": []object{{"folder": "", "tags": []string{}, "entries": []object{{
			"key": "errcheck", "target": "source", "severity": "error", "trial": false,
			"rules": []string{"go.err.1"}, "files": []string{}, "exempt": []string{},
		}, {
			"key": "funlen", "target": "source", "severity": "error", "trial": false,
			"rules": []string{"go.fun.1"}, "files": []string{}, "exempt": []string{},
			"options": object{"lines": 60, "statements": 40},
		}}}},
		"own":      []object{file(".golangci.yml", own.String())},
		"left_out": []any{},
		"level":    []any{},
		"changed":  []any{},
		"shown":    []any{},
	}})
}

// built checks that out answers a built file that holds the project's first row, mark and all, so that no refusal is
// timed. It gives the count of files answered.
func built(out []byte, mark string) (int, error) {
	var answer struct {
		OK *struct {
			Files []struct {
				Role string `json:"role"`
				Text string `json:"text"`
			} `json:"files"`
		} `json:"ok"`
	}
	if err := json.Unmarshal(out, &answer); err != nil || answer.OK == nil {
		return 0, fmt.Errorf("answered no files: %.300s", out)
	}
	for _, f := range answer.OK.Files {
		if f.Role == "built" && strings.Contains(f.Text, firstRow) && strings.Contains(f.Text, "instead"+mark) {
			return len(answer.OK.Files), nil
		}
	}
	return 0, fmt.Errorf("no built file holds the project's row: %.300s", out)
}

func timed(name string, config wazero.RuntimeConfig, wasm, in []byte, mark string, runs int) error {
	ctx := context.Background()
	rt := wazero.NewRuntimeWithConfig(ctx, config.
		WithCoreFeatures(api.CoreFeaturesV2&^api.CoreFeatureReferenceTypes).
		WithMemoryLimitPages(1<<16).
		WithCloseOnContextDone(true))
	defer rt.Close(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(experimental.WithFunctionListenerFactory(ctx, listener{}), rt); err != nil {
		return err
	}
	start := time.Now()
	cm, err := rt.CompileModule(experimental.WithCompilationWorkers(
		experimental.WithFunctionListenerFactory(ctx, listener{counts: true}), 2), wasm)
	if err != nil {
		return err
	}
	fmt.Printf("%s: the module compiled or read in %.1f s, outside the call's limit\n", name, time.Since(start).Seconds())
	for i := 1; i <= runs; i++ {
		// The context can end, as gragas's does, so wazero watches it; the deadline is far past the limit.
		call, cancel := context.WithTimeout(ctx, 10*time.Minute)
		mem := &memory{}
		call = experimental.WithMemoryAllocator(call, experimental.MemoryAllocatorFunc(func(_, _ uint64) experimental.LinearMemory { return mem }))
		call = context.WithValue(call, depthKey{}, new(int))
		var out, log bytes.Buffer
		cfg := wazero.NewModuleConfig().WithName("").WithStdin(bytes.NewReader(in)).WithStdout(&out).WithStderr(&log).WithStartFunctions()
		start = time.Now()
		mod, err := rt.InstantiateModule(call, cm, cfg)
		if err == nil {
			_, err = mod.ExportedFunction("_start").Call(call)
		}
		took := time.Since(start)
		cancel()
		var exit *sys.ExitError
		if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == 0) {
			return fmt.Errorf("call %d after %s: %w: %s", i, took, err, log.String())
		}
		if mod != nil {
			if err := mod.Close(ctx); err != nil {
				return err
			}
		}
		files, err := built(out.Bytes(), mark)
		if err != nil {
			return fmt.Errorf("call %d: %w", i, err)
		}
		fmt.Printf("%s: call %d took %.2f s of %s, %d files, %d bytes answered, sha256 %x, memory %d MiB\n",
			name, i, took.Seconds(), timeLimit, files, out.Len(), sha256.Sum256(out.Bytes()), mem.peak>>20)
	}
	return nil
}

type depthKey struct{}

// listener is gragas's: every function entered and left is checked for a closed module, and the module's own are
// counted for their depth.
type listener struct{ counts bool }

func (l listener) NewFunctionListener(api.FunctionDefinition) experimental.FunctionListener { return l }

func (l listener) Before(ctx context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	if mod.IsClosed() {
		panic(sys.NewExitError(sys.ExitCodeDeadlineExceeded))
	}
	if !l.counts {
		return
	}
	depth := ctx.Value(depthKey{}).(*int)
	if *depth++; *depth >= callFrames {
		panic("wasm error: stack overflow")
	}
}

func (l listener) After(ctx context.Context, mod api.Module, _ api.FunctionDefinition, _ []uint64) {
	if mod.IsClosed() {
		panic(sys.NewExitError(sys.ExitCodeDeadlineExceeded))
	}
	if l.counts {
		*ctx.Value(depthKey{}).(*int)--
	}
}

func (listener) Abort(context.Context, api.Module, api.FunctionDefinition, error) {}

// memory is one instance's linear memory, grown by doubling up to gragas's limit.
type memory struct {
	buf  []byte
	peak int
}

func (m *memory) Reallocate(n uint64) []byte {
	if n > memoryLimit {
		return nil
	}
	if n <= uint64(cap(m.buf)) {
		m.buf = m.buf[:n]
		return m.buf
	}
	grown := make([]byte, n, min(max(n, 2*uint64(cap(m.buf))), memoryLimit))
	copy(grown, m.buf)
	m.buf = grown
	m.peak = max(m.peak, cap(grown))
	return m.buf
}

func (m *memory) Free() { m.buf = nil }
