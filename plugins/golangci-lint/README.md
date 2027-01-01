# golangci-lint

The golangci-lint plugin. It does not extend: it places `.golangci.yml` below `.gragas/presets/golangci-lint/`, and a run
names it with `--config`. The text of the file is strict JSON, which YAML reads alike.

From 6.0.0 the rulebook writes `presets/golangci-lint/settings.yml` and the project writes `project.yml`, both YAML. The
plugin's `build` writes the placed file with the project's own lines in it (`project_build.go`); lines it refuses are not
joined, and the refusal says why. A build refuses a project's file that names a custom linter, as a read and a run do. A file
belongs to its deepest package: a linter a nested package does not bind is left out in its folder by a path row, or
`not_done` names the rule and the folder where no row can say it. `compare` answers each line of `project.yml` against the rulebook's (`compare.go`). A weaker line that no rule names has its setting in `theirs`, as `linters.exclusions.paths-except: internal/old/`, so the same text under another key is another value. A weaker row of `severity.rules` names its setting with a rule too: golangci-lint 2.15.0 also runs it under `linters.exclusions.rules`, where it drops what it matches. Where a line gives a linter's setting another number, `ours` is the linter's whole options as the entry has them and `theirs` the same with the file's own lines merged in, so gragas can keep the number for good. A kept object holds each other setting the file gives that linter too, and each looser one has its own line, but for one `compare` can't judge, which is in `unread`. A file that switches a check of the linter off, as `funlen.lines` below 0 does, gives no object. A whole number reaches the tool as one, from either file (`tool_test.go` holds both).

A rule on trial fails a run as an enforced one does, since golangci-lint has one exit code for any finding, and
`not_done` says so.

A binding's `options` are its linter's `linters.settings` block. `build` joins them to `settings.yml`'s block key by
key only when they hold the same keys; under one, a member of the same name is equal whole. Else it is refused by
name (`join_options.go`).

depguard with no list of its own refuses every import that is not of the standard library. Where neither
`settings.yml` nor a binding's options give it one under `rules`, `build` refuses its entry by rule and linter
(`refused_by_default.go`). So is an entry of another target than source.

depguard judges a file by every rule that matches it, so a rule of the project's own only forbids more: `compare`
answers each of its lines as `extra`, its `files` and `allow` too. `compare` is not given `settings.yml`, so it reads
the built file, and takes a rule as the project's own where no entry has its name, the built rule holds nothing
`project.yml` doesn't say, and every other rule of the built file is an entry's or `project.yml`'s. Else, and where no
entry gives depguard a rule, a new rule's `files`, `allow` and `list-mode` are listed as not judged. One case it can't
see: a rule of `settings.yml`'s that `project.yml` writes over whole, its `deny` rows too, reads as the project's own.

The built file sets `run.relative-path-mode` to `gitroot`, so a path in it is read from the repository's root, wherever
the file stands and also when the tool starts in a module below the root. A project that is no git repository gets an
error of the tool's own. The project's own rows count from the repository's root, wherever its folder lies in it. Inside a git hook git may set `GIT_DIR`, and then the tool takes the folder it started in for the root: right at
the root, wrong below it. A fixture run's folder is no repository, so it loads a copy of the file that sets `wd` and
differs in nothing else. A `project.yml` that sets another mode
is refused. In a `go.work` project, write a path with the module's folder. A project with no `go.mod` or `go.work` at
its root is "did not run". Of the named files, those of a module under a folder named `testdata` are left out, as `go`
leaves `testdata` out of `./...`; gragas runs the tool with `go.work` off, so none holds them.

On Windows, start golangci-lint in a folder named in full. In one reached by its short (8.3) name, one with `~1` in
it, git answers with the long name, the tool's files keep the short one, and a path the built file leaves out matches
nothing: what it should leave out is reported.

It also sets `issues.max-issues-per-linter` and `max-same-issues` to 0 and `uniq-by-line` to false, so a run of the
placed file shows every finding.

`build` writes the placed file in one call: the rulebook's settings with the entries, then the project's `project.yml`
merged into it. Below, *the preset* and *the merge* name those two steps of `build`; neither is an operation of the
contract.

The preset is strict JSON with no mark comment, which YAML reads alike. In the merge, objects join key by key, the
project winning a value. These lists keep the rulebook's rows beside the project's (`lists.go`): `linters.enable` and
`disable`, depguard's `deny`, forbidigo's `forbid`, revive's `rules`, gomodguard_v2's `blocked` and
`linters.exclusions.rules`. A row the project writes over one of the rulebook's takes its place, any other list is the
project's as written, and a linter in one of `enable` and `disable` by the project's word leaves the other. What the
project's lines weaken is not refused here: `compare` answers it.

The preset always sets `severity.default` to `error` (`paths.go`), which golangci-lint needs beside `severity.rules`.

The merge refuses what the project may not say at all: `issues.fix`, `run.modules-download-mode`,
`run.relative-path-mode`, a `linters` set the plugin cannot run, a second file, and YAML it cannot hold to one reading.

A file whose keys or strings hold the character U+0085, U+2028 or U+2029 is refused, the rulebook's and the project's:
golangci-lint may read it in a `.yml` file as a line break, so it would read another value than the one written.

Turn a rule off by gragas's exemption or rung. The engine sends `project.yml` to `build` and `compare`
as `own`, the file the manifest's `build.own` names.
Its standard rule set is `standard.yaml`, folded into the project's entries by `fold.go`. The manifest's answer is
held by `answers_test.go`, its cases by `cases_test.go`, and the joining of lists by
`merge_test.go`, `lists_test.go` and the goldens of `7.0.0/testdata/golden`.

## Moving from 5.0.0 or earlier

The placed file is `.gragas/presets/golangci-lint/.golangci.yml`, where 5.0.0 placed `golangci.yml` below `.gragas/`. The rulebook's
`settings.yml` is `settings.yml`, and the project's `project.yml` is `project.yml`; JSON text is YAML, so renaming
the files is enough. A command in CI or a hook that names the old file with `--config` names the new one.

## The rulebook's settings.yml

The rulebook keeps `presets/golangci-lint/settings.yml` by hand, for what a binding has no place for: settings blocks,
exclusions, `run` keys. The preset is that file, with `linters.enable` and the severities from the bindings and the
fixed keys above (`settings.go`). The file is one YAML mapping, `{}` for no settings, with no alias, anchor, tag, merge
key or second document. Refused by name, since the
bindings and the plugin decide them: `version`, `severity`, `linters.enable`, `linters.disable`, `linters.default`,
`linters.fast-only`, `issues.max-issues-per-linter`, `issues.max-same-issues`, `issues.uniq-by-line` and
`run.relative-path-mode`. So is a dotted key in the root, in `linters`, in `formatters` or in `formatters.exclusions`:
write nested objects. A block under `linters.settings` whose linter does not run (no binding has it on, and it is
none of the five the tool runs by default) is left out of the file, and the answer's notes name it. A block that is no
linter's is refused. The preset also refuses an entry whose key is neither a linter the tool can enable nor one of its
formatters, such as `typecheck` (`enable.go`).

## A formatter as an entry

An entry's key may name a formatter: `gci`, `gofmt`, `gofumpt`, `goimports`, `golines` or `swaggo`, written exactly so.
It takes no options: its settings go under `formatters.settings` in `settings.yml`, and a block for it under `linters.settings` is refused. `build` writes it under
`formatters.enable`, beside the formatters that `settings.yml` or the project's file turns on. A finding names the
formatter where a linter's finding names the linter. The config read runs `golangci-lint linters` and then
`golangci-lint formatters`, and is unreadable unless both answer. `compare` takes a formatter as on only where
`formatters.enable` names it, whatever `linters.default` says.

What a bound formatter does not check, seen with golangci-lint 2.15.0:

- A file the build leaves out, such as one with `//go:build ignore` or a name for another system, is not reported. The
  entry holds its rule for the files of the build only.
- A generated file is not reported unless `linters.exclusions.generated` is `disable`. `formatters.exclusions.generated`
  made no difference to `golangci-lint run`.
- `//nolint:gofumpt` and `//nolint:all` silence a formatter's finding, and `comments` lists them. So do
  `linters.exclusions.rules` naming the formatter and `formatters.exclusions.paths`.

## A project's exceptions

One form: a row the project adds to `linters.exclusions.rules` in `project.yml`, with a path and its linters:

```json
{"path": "(^|/)tools/flags/", "linters": ["depguard"], "text": "from list 'cli-flags'"}
```

`build` takes the row as written, and `compare` answers what the project's lines weaken. depguard reports an import once
for each list that denies it, and names the list, so two lists need two rows.

`linters.exclusions.paths` is for vendored and generated folders, where no linter should speak; it shows in the entries.
To spare one rule, write a row.
`build` adds `(^|/)node_modules/` to that list, and to `formatters.exclusions.paths`, so that
the linters' issues in an npm package's Go files are not reported. By golangci-lint's documentation those files are
still analyzed, and `typecheck` errors are not excluded.

## The rules at report

`build` writes `shown.yml` where a rule is at report or a value waits for a person: golangci-lint's own config with
those alone and every other linter and formatter off. `gragas` prints `golangci-lint run --config <that file>`.
golangci-lint takes one file for the whole repository, so a rule at report in one folder runs on every folder in that
run.

## A report of your own run

`report` counts the file of `golangci-lint run --output.json.path <file>` by rule and file. An issue counts under each
rule bound to its linter for that file, so a linter that stands for several rules counts under each of them.

## Comments

`comments` lists, in `.go` files, `//nolint`, revive's `//revive:disable`, gosec's `#nosec` and `//gosec:disable`,
`//gocyclo:ignore`, `//gocognit:ignore`, `//iface:ignore`, `//godoclint:disable` and `//exhaustive:ignore`, each from
its line to the last line it covers. gosec, exhaustive and godoclint can cover lines above the comment too: gosec and
exhaustive hold a comment to the node Go's parser ties it to, and godoclint takes a group at the left margin, with an
empty line below it, for the whole file. `//lint:ignore` and `//NOLINT` switch nothing off in golangci-lint 2.15.0, and
are not listed. Neither is forbidigo's `//permit`, which golangci-lint turns off. A generated file is hidden whole,
from linters and formatters alike,
unless `linters.exclusions.generated` is `disable`, and its header is not listed.

## Entries

One entry for each linter, on or off, with its `linters.settings` block in `options`, and one, on, for each block that
is no linter's. The block is written as the tool reads it, keys lower-cased and a dotted key as the nested one
(`options.go`), so a lost `deny` or `forbid` row is a difference of the linter's entry. `linters.exclusions.rules` and
`linters.exclusions.paths` are entries of their own, with their rows in `options`, and so is
`linters.exclusions.generated`, `paths-except` and `presets`, `formatters.exclusions.generated` and `paths`, and
`run.go`, each where it is written.

The preset refuses an entry under a linter's name from golangci-lint 1 (`plugin.go` lists them), and names the one to
use, since golangci-lint refuses a file that enables one. A disable of `gosimple` or `stylecheck` counts as one of
`staticcheck`.

`formatters` in the rulebook's `settings.yml` can turn a formatter on with no binding: it adds findings that no rule
names, and hides none.

## Refused configs

A config that names a custom linter is refused, in a read, in a run and in a build (`plugin.go`). A run also refuses
`output.formats.<format>.path` and gocritic's `ruleguard` settings, which a read accepts (`runOnly`). The manifest's
`config_loads_code: false` rests on these, so read the tool's loader again when `tool_versions` grows.

A run and the preset refuse these keys, which would leave findings out with no word of it (`hides.go`): `issues.new`
other than false, a `new-from-*` that is not empty, `run.tests` other than true, `linters.fast-only` other than false,
an `output.path-prefix`, a `run.relative-path-mode` other than `wd` or `gitroot`, and a `run.go` under 1.22 or that is no Go
version (without it the tool reads `go.mod`). Take the key out. For a finding in old code or in a test, use an
exemption in gragas.

A run, the preset and the merge refuse `issues.fix` other than false, which rewrites the sources and drops what it
fixed from the report, and `run.modules-download-mode` other than `readonly` or `vendor`, which lets a run write
`go.mod` and `go.sum` (`writes`).

## A run over named files

golangci-lint takes named files of one folder only, and only `.go` files, so the plan runs it once a folder
(`run.go`): sixteen steps a round, three rounds, the first of them a read of the named files, so at most 47 folders and
256 files, and more are refused. A named `go.mod` is taken too, since `gomoddirectives` reads it: below the root its
folder is linted, and at the root it is read from the package of a named `.go` file of its module.

The tool does not read a file its build leaves out, and says nothing of it. So a run is "did not run", with the file's
name, unless the file's name and build lines put it in the build (`build.go`). A tag of `run.build-tags` counts as set
and any other tag of your own as unset. The run's system and Go version are not known to the plugin, so a line or a file
name that turns on them is "did not run" too.
A file with `//go:build go1.22` is such a file, though most Go versions build it. The findings answer
holds one
`ran` for all the runs. It is false where a named file is neither `.go` nor a `go.mod`, where a `go.mod` at the root is
named with no `.go` file of its module, where a run failed (the answer then says the tool's own error text), and where a folder has `typecheck` findings alone, since the tool runs no other linter over code it
cannot type-check. A run over the whole project names no file and is one run. A finding at a path that is no file of the
project, outside it or its root, keeps the tool's message and has no path, line or column.
