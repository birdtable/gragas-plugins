# go-vet

The Go analyzers plugin, as its own tool: `go vet -vettool=<the installed build>`. The manifest's delivery is `none`:
the analyzers are code, so there is nothing to place and nothing to extend, and the manifest names no analyzers module,
because that is the project's choice. The project's `tools/go.mod` holds it as a `tool` line, which `go get -tool`
writes, and the plugin reads that one line with `golang.org/x/mod/modfile` (the module path checked with
`x/mod/module`) and `tools/go.sum` as three fields a line, refusing any other shape.

The plan has three rounds: read the two files; ask `go list` for the files go analyses and
`go tool -modfile=tools/go.mod -n <name>` for the installed build; then run `go vet -json -vettool=<that path> ./...`. The install needs the `go` line of `tools/go.mod` at 1.24 or later,
which `go get -tool` raises it to, and the tool range is `>=1.24.0 <2.0.0` for the same reason.

The plugin imports `golang.org/x/mod` (BSD-3-Clause, see `NOTICES`) and copies nothing from gragas. The fixture
analyzers in `3.0.1/testdata/analyzers` are used by the tests only.

`go vet` exits 0 over the files it has when it leaves others out, so a `.go` fixture that `go list` does not name (left
out by a build line or its name, in a `testdata` folder or in a nested module) ends the run as not run, with the file's
name.

Not here: the cgo check of a project's tag naming a C library. The wire carries no field for a project's tags, so the
check waits for a tags field on the plan request.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's analyzers with its
rules yet: when a rule binds go, it prints
`go: no reader is held for this tool, so its rules were not checked`.

- `gragas plugin record --op findings` records a run of the tool.
- The plugin has no preset. `gragas preset` refuses a rulebook whose rules bind go, since nothing writes one,
  unless the rulebook lists the tool under `hand_written_presets`, which it may only while no installed plugin serves
  the tool. `gragas prove` never starts the plugin.
