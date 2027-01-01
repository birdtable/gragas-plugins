# go

The Go analyzers plugin, named for its tool. The manifest names no analyzers module, because that is the project's
choice: the project's `tools/go.mod` holds it as a `tool` line, which `go get -tool` writes, and the plugin reads that
one line with `golang.org/x/mod/modfile` (the module path checked with `x/mod/module`) and `tools/go.sum` as three
fields a line, refusing any other shape.

## What is built

The delivery is `place`. The build writes `go-analyzers.json`, one file for the repository, at
`.gragas/presets/go/go-analyzers.json`:

```json
{"build": "example.com/x/cmd/analyzers", "on": ["errwrap"], "flags": {"errwrap.strict": "true"}}
```

`on` is the key of each entry that is on in some folder, and `flags` are the flags of those entries, each named
`<analyzer>.<flag>`. `build`, absent where no entry names one, is the tool line that runs. An entry's options may hold
`build` and `flags`, and no other key; an entry takes no value. An analyzer whose name is a flag of `go vet` is refused,
since the plan could not switch it on.

A flag's value is a list of words with no comma, also for one word (`["a", "b"]`, `["3"]`, `["true"]`), as gragas
fills one from a project's place; the file joins the words with commas. The file holds one build and, for each analyzer, one set of flags, so what `entries` reads back of an entry
must be its options as written. An entry that is on names the build where any that is on names one; the entries of one
analyzer that are on give the same flags in every folder; and an entry with neither has no options, not `{}`. Anything
else is refused at the entry, with what to write.

With no analyzer on there is no `go-analyzers.json`, and the build writes `shown.json`, which no run reads. It also
holds what is at report and what the project's changes show.

go vet has one run, with no level and no glob, so the build names as not done what asks for either: a rule at warn or on
trial fails like any other; an analyzer stays on where another rule or folder has it on; a rule's file globs and
exemptions do not narrow it; and a change of a value has nothing to change. The plugin takes no lines of a project's
own: with `.gragas/presets/go/project.json` there, the build is refused.

## The run

The plan has three rounds: read `tools/go.mod`, `tools/go.sum` and the placed file; ask `go list` for the files go
analyses and `go tool -modfile=tools/go.mod -n <tool line>`, by its whole path, for the installed build; then run
`go vet -json -vettool=<that path> <analyzers and flags> ./...`, with `-<name>=true` for each analyzer in `on`, so no
other of the build runs. The runs take `tools/go.mod` and `tools/go.sum` from the folder the plan read them in: no step
places a file. A flag with an empty value is refused. An analyzer that needs a flag which is not there checks
nothing: the plan's run does not tell it, since the plugin can't know which flags an analyzer needs, and the run line
does. A project with no placed file, or with one that does not read, is refused. The install needs
the `go` line of `tools/go.mod` at 1.24 or later, which `go get -tool` raises it to, and the tool range is
`>=1.24.0 <2.0.0` for the same reason.

The run line for a hook or CI is
`go tool -modfile=tools/go.mod go-analyzers --config .gragas/presets/go/go-analyzers.json ./...`. It needs a release of
the analyzers whose command takes `--config`. It ends on `./...`, which `go` answers only inside a module and which
leaves out a module below, so the manifest says the tool needs one (`wiring.go_module`): where no `go.mod` lies in the
project's folder or above it, `gragas` prints neither line and says why.

The plugin imports `golang.org/x/mod` (BSD-3-Clause, see `NOTICES`) and copies nothing from gragas. The fixture
analyzers in `5.0.2/testdata/analyzers` are used by the tests only.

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

The install line names birdtable's analyzers, so a rulebook with analyzers of its own is not served by it.

## What works today

- `gragas plugin record --op findings` records a run of the tool.
- `entries` reads `go-analyzers.json`: one entry for each analyzer in `on`, with the build and its flags as options. A
  gragas that reads a placed file through its plugin compares a project's file with the release's by these; an earlier
  one says the go rules were not checked.
