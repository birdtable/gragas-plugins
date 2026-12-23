# go-vet

The Go analyzers plugin, as its own tool: `go vet -vettool=<the installed build>`. The manifest's delivery is `place`:
the analyzers are code, so nothing is extended, and the manifest names no analyzers module, because that is the
project's choice. The one file placed is `.gragas/presets/go/go-analyzers.json`: `{"build": ..., "flags": {...}}`.
`build` is the path of the `tool` line that runs, left out for the only one; `flags` holds each flag by the name `go vet`
takes, `<analyzer>.<flag>`, with its value as text. Both come from the options of the entries, and two entries that
name different builds or give one flag two values are refused, as is an entry with a value. A project
with no placed file, or with one that holds anything else than those two keys, each once, is not run. The project's `tools/go.mod` holds it as a `tool` line, which `go get -tool`
writes, and the plugin reads that one line with `golang.org/x/mod/modfile` (the module path checked with
`x/mod/module`) and `tools/go.sum` as three fields a line, refusing any other shape.

The plan has three rounds: read `tools/go.mod`, `tools/go.sum` and the placed file; ask `go list` for the files go analyses and
`go tool -modfile=tools/go.mod -n <name>` for the installed build; then run `go vet -json -vettool=<that path> ./...`. The install needs the `go` line of `tools/go.mod` at 1.24 or later,
which `go get -tool` raises it to, and the tool range is `>=1.24.0 <2.0.0` for the same reason.

The plugin imports `golang.org/x/mod` (BSD-3-Clause, see `NOTICES`) and copies nothing from gragas. The fixture
analyzers in `4.0.0/testdata/analyzers` are used by the tests only.

`go vet` exits 0 over the files it has when it leaves others out, so a `.go` or `.s` fixture that `go list` does not name (left
out by a build line or its name, in a `testdata` folder or in a nested module) ends the run as not run, with the file's
name.

`go list` loads what the fixtures import, so it can fetch a module that a fixture's `go.mod` requires and `go.sum` has
lines for, from the module proxy or from the module's own host; `go tool -n` fetches and builds the analyzers.

The report is read from stdout and stderr alike: go 1.26 and later passes it on stdout when the analyzers were built
with `golang.org/x/tools` 0.38.0 or later, and it arrives on stderr otherwise. **3.0.0 read stderr alone, so with those
versions it could report no finding where `go vet` found some: upgrade, and run again.**

Not here: the cgo check of a project's tag naming a C library. The wire carries no field for a project's tags, so the
check waits for a tags field on the plan request.

## What works today

Installing this plugin does not make `gragas check` use it. go vet takes no config file, so check compares nothing
for it: when a rule binds go, it says
`go rules were not checked: it takes no config file, so there is nothing to compare them with; the flags it is run with are not read`.
A gragas up to v0.2.0 says instead that no reader is held for this tool.

- `gragas plugin record --op findings` records a run of the tool.
- The preset writes the placed file from the entries' options. `gragas prove` never starts the plugin.
