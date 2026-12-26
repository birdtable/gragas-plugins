# golangci-lint

The golangci-lint plugin. It does not extend: it places `.golangci.yml` at the project's root, and golangci-lint finds
it there. The text of the file is strict JSON, which YAML reads alike.

From 6.0.0 the rulebook writes `presets/golangci-lint/settings.yml` and the project writes `project.yml`, both YAML. The
plugin's `build` writes the placed file with the project's own lines in it (`project_build.go`); lines it refuses are not
joined, and the refusal says why. `compare` answers each line of `project.yml` against the rulebook's (`compare.go`). A whole number reaches the tool as one, from either file (`tool_test.go` holds both).

A binding's `options` are its linter's `linters.settings` block. `build` joins them to `settings.yml`'s block key by
key only when they hold the same keys; under one, a member of the same name is equal whole. Else it is refused by
name (`join_options.go`).

depguard with no list of its own refuses every import that is not of the standard library. Where neither
`settings.yml` nor a binding's options give it one under `rules`, `build` refuses its entry by rule and linter
(`refused_by_default.go`). So is an entry of another target than source.

The placed file sets `run.relative-path-mode` to `cfg`, so a path in it is read from the folder the file stands in, the
project root, also when the tool starts in a module below it. A run that reads another file sets `wd`. A `project.yml` that sets another mode
is refused. In a `go.work` project, write a path with the module's folder. A project with no `go.mod` or `go.work` at
its root is "did not run".

It also sets `issues.max-issues-per-linter` and `max-same-issues` to 0 and `uniq-by-line` to false, so a run of the
placed file shows every finding.

`build` writes the placed file in one call: the rulebook's settings with the entries, then the project's `project.yml`
merged into it. Below, *the preset* and *the merge* name those two steps of `build`; neither is an operation of the
contract.

The preset is strict JSON with no mark comment, which YAML reads alike. In the merge, objects join key by key, the
project winning a value. The rulebook's lists hold their entries whatever the project writes (`lists.go`):

- `linters.enable`, depguard's `deny`, forbidigo's `forbid`, revive's `rules`, gomodguard_v2's `blocked` and
  `linters.exclusions.rules` are joined, the rulebook's entries first.
- Any other list of the preset is taken only where it starts with the preset's entries, in order.
- A `linters.disable` of an enabled linter, a `deny`, `forbid` or `blocked` row written again with other content, and
  another `allow`, `files` or `list-mode` on a depguard rule of the preset are refused, naming what would be lost.

The preset always sets `severity.default` to `error` (`severity.go`), which golangci-lint needs beside `severity.rules`.
The merge refuses another default, a `severity` that is no mapping, and a row of the project's that names no linter or
one the rulebook has on, since the first row that matches wins.

Beside its lists, the merge refuses what would switch off or hide what the rulebook holds (see Entries); what else a
project adds is taken.

A file whose keys or strings hold the character U+0085, U+2028 or U+2029 is refused, the rulebook's and the project's:
golangci-lint may read it in a `.yml` file as a line break, so it would read another value than the one written.

Turn a rule off by gragas's exemption or rung. The engine sends `project.yml` to `build` and `compare`
as `own`, the file the manifest's `build.own` names.
Its standard rule set is `standard.yaml`, folded into the project's entries by `fold.go`. The manifest's answer is
held by `answers_test.go`, its cases by `cases_test.go`, and the joining of lists by
`merge_test.go`, `lists_test.go` and the goldens of `7.0.0/testdata/golden`.

## Moving from 5.0.0 or earlier

The placed file is `.golangci.yml` at the root, where 5.0.0 placed `golangci.yml` below `.gragas/`. The rulebook's
`settings.yml` is `settings.yml`, and the project's `project.yml` is `project.yml`; JSON text is YAML, so renaming
the files is enough. A command in CI or a hook that names the old file with `--config` can drop the flag.

## The rulebook's settings.yml

The rulebook keeps `presets/golangci-lint/settings.yml` by hand, for what a binding has no place for: settings blocks,
exclusions, `run` keys. The preset is that file, with `linters.enable` and the severities from the bindings and the
fixed keys above (`settings.go`). The file is one YAML mapping, `{}` for no settings, with no alias, anchor, tag, merge
key or second document. Refused by name, since the
bindings and the plugin decide them: `version`, `severity`, `linters.enable`, `linters.disable`, `linters.default`,
`linters.fast-only`, `issues.max-issues-per-linter`, `issues.max-same-issues`, `issues.uniq-by-line` and
`run.relative-path-mode`. So is a dotted key in the root or in `linters`: write nested objects. A block under `linters.settings` whose linter does not run (no binding has it on, and it is
none of the five the tool runs by default) is left out of the file, and the answer's notes name it. A block that is no
linter's is refused. The preset also refuses an entry whose key is no linter the
tool can enable, such as a formatter or `typecheck` (`enable.go`).

## A project's exceptions

One form: a row the project adds to `linters.exclusions.rules` in `project.yml`. A row has a path that does not match
everything and names its linters. For depguard, forbidigo, revive and gomodguard_v2, where the rulebook sets them, it
also has a `text` or `source` that does not match every finding:

```json
{"path": "(^|/)tools/flags/", "linters": ["depguard"], "text": "from list 'cli-flags'"}
```

depguard reports an import once for each list that denies it, and names the list, so two lists need two rows. The check of a `text` or `source` is
narrow: a phrase that every finding of the linter holds, such as "is not allowed" for depguard, passes it and still
spares them all, so a reviewer reads the phrase.

`linters.exclusions.paths` is for vendored and generated folders, where no linter should speak; it shows in the entries,
and a path that matches everything is refused. To spare one rule, write a row.

## Entries

One entry for each linter, on or off, with its `linters.settings` block in `options`, and one, on, for each block that
is no linter's. The block is written as the tool reads it, keys lower-cased and a dotted key as the nested one
(`options.go`), so a lost `deny` or `forbid` row is a difference of the linter's entry. `linters.exclusions.rules` and
`linters.exclusions.paths` are entries of their own, with their rows in `options`, and so is
`linters.exclusions.generated`, `paths-except` and `presets`, `formatters.exclusions.generated` and `paths`, and
`run.go`, each where it is written.

The project's file may exclude a linter of the rulebook by a path that is not every path, and may set what the
rulebook's file does not hold. Refused by name: a row of the project's with no `path` or `linters`, or one whose regexp matches all of four probe
paths, `paths-except`, the tool's `presets`, and another value for a setting of the rulebook's (`exclusions.go`),
and a `linters.disable` that is no list or a `linters.fast-only` other than false (`lists.go`). So is what hides the
rulebook's findings, where the rulebook's file says otherwise: `issues.new` and each `new-from-*`, `run.tests` false,
a disable of a linter on by the tool's default, and `linters.default` `none` or `fast`.
The preset refuses an entry under a linter's name from golangci-lint 1 (`plugin.go` lists them), and names the one to
use, since golangci-lint refuses a file that enables one.
A disable of `gosimple` or `stylecheck` counts as one of `staticcheck`, and what the rulebook's file sets under `issues`
or `linters.exclusions` is not the project's to change: its report caps and `generated` among them. `issues.new` false
and an empty `new-from` key hide nothing and are taken.

`formatters` in the rulebook's `settings.yml` can turn a formatter on with no binding: it adds findings that no rule
names, and hides none.

## Refused configs

A config that names a custom linter is refused, in a read and in a run (`plugin.go`). A run also refuses
`output.formats.<format>.path` and gocritic's `ruleguard` settings, which a read accepts (`runOnly`). The manifest's
`config_loads_code: false` rests on these, so read the tool's loader again when `tool_versions` grows.

A run and the preset refuse these keys, which would leave findings out with no word of it (`hides.go`): `issues.new`
other than false, a `new-from-*` that is not empty, `run.tests` other than true, `linters.fast-only` other than false,
an `output.path-prefix`, a `run.relative-path-mode` other than `wd`, and a `run.go` under 1.22 or that is no Go
version (without it the tool reads `go.mod`). Take the key out. For a finding in old code or in a test, use an
exemption in gragas.

A run, the preset and the merge refuse `issues.fix` other than false, which rewrites the sources and drops what it
fixed from the report, and `run.modules-download-mode` other than `readonly` or `vendor`, which lets a run write
`go.mod` and `go.sum` (`writes`).

## A run over named files

golangci-lint takes named files of one folder only, and only `.go` files, so the plan runs it once a folder
(`run.go`): sixteen steps a round, three rounds, the first of them a read of the named files, so at most 47 folders and
256 files, and more are refused.

The tool does not read a file its build leaves out, and says nothing of it. So a run is "did not run", with the file's
name, unless the file's name and build lines put it in the build (`build.go`). A tag of `run.build-tags` counts as set
and any other tag of your own as unset. The run's system and Go version are not known to the plugin, so a line or a file
name that turns on them is "did not run" too.
A file with `//go:build go1.22` is such a file, though most Go versions build it. The findings answer
holds one
`ran` for all the runs. It is false where a named file is not `.go`, where a run failed (the answer then says the tool's
own error text), and where a folder has `typecheck` findings alone, since the tool runs no other linter over code it
cannot type-check. A run over the whole project names no file and is one run. A finding at a path that is no file of the
project, outside it or its root, keeps the tool's message and has no path, line or column.
