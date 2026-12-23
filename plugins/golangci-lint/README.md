# golangci-lint

The golangci-lint plugin. It does not extend: it places `golangci.yml` (under `.gragas/presets/golangci-lint/`), and the setting is
`golangci-lint run --config <the placed file>`. The text of the file is strict JSON, which YAML reads alike, and the name
is `.yml` because golangci-lint takes the format from it (https://golangci-lint.run/docs/configuration/file/). Under
`.json` it reads every number as a float, and a setting that takes a whole number alone, such as revive's
`argument-limit`, stops revive from starting.

5.0.0 needs a rulebook release that ships `golangci.yml`: on rulebook 2.0.0 its preset is not placed. Use 3.1.0 there,
the version that release pins. It has the fault too that 5.0.0 mends, through `project.json`: a setting a linter takes
only as a whole number, written there, gets a run that fails. Don't use 4.0.0 or 4.1.0: no rulebook release pins them,
and in them the rulebook's `settings.json` is read that way too.

From 5.0.0 a whole number reaches the tool as one, whether the rulebook's `settings.json` or the project's
`project.json` writes it (`tool_test.go` holds both).

From v0.2.0 gragas reads `project.json`: it hands the file to the plugin's merge, and the placed `golangci.yml` holds the
rulebook's settings with the project's joined to them. A file that the merge refuses is not joined, and the refusal says
why.

The placed file sets `run.relative-path-mode` to `wd`, so a path in it, and a finding's path, is read from the project
root, where the tool runs, and not from the file's own folder below `.gragas/`. A `project.json` that sets another mode
is refused. In a `go.work` project, write a path with the module's folder. A project with no `go.mod` or `go.work` at
its root is "did not run".

It also sets `issues.max-issues-per-linter` and `max-same-issues` to 0 and `uniq-by-line` to false, so a run of the
placed file shows every finding.

The preset is strict JSON with no mark comment, since gragas merges the project's own `project.json` into it with the
plugin's `Merge`, and the merge reads JSON only. Objects join key by key, the project winning a value. The rulebook's
lists hold their entries whatever the project writes (`lists.go`):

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

Turn a rule off by gragas's exemption or rung. The engine sends `project.json` to the merge at the path of the
manifest's `merge.file`, `golangci.yml`; the merge refuses a project file at any other path (`merge.go`).
Its standard rule set is `standard.yaml`, folded into the project's entries by `fold.go`. The manifest's answer is
held by `answers_test.go`, its cases by `cases_test.go`, and the merge by `merge_test.go`, `lists_test.go` and the
goldens of `5.0.0/testdata/golden`.

## Moving from 3.x or 4.x

Those versions place `golangci.json`. In them a `project.json` that writes a setting a linter takes only as a whole
number (revive's `argument-limit` is one) gets a run that fails, and in 4.x a `settings.json` that writes one does too.

On the update, `gragas upgrade` takes away a `golangci.json` that nobody changed and places `golangci.yml`. One changed
by hand stops the upgrade, which names it: move it away or delete it, then upgrade again. A command in CI or a hook
that names `golangci.json` with `--config` has to name `golangci.yml` after the upgrade; golangci-lint finds neither
file by itself. The changelog's 5.0.0 entry says what else to change by hand.

## The rulebook's settings.json

The rulebook keeps `presets/golangci-lint/settings.json` by hand, for what a binding has no place for: settings blocks,
exclusions, `run` keys. The preset is that file, with `linters.enable` and the severities from the bindings and the
fixed keys above (`settings.go`). The file is one strict JSON object, `{}` for no settings. Refused by name, since the
bindings and the plugin decide them: `version`, `severity`, `linters.enable`, `linters.disable`, `linters.default`,
`linters.fast-only`, `issues.max-issues-per-linter`, `issues.max-same-issues`, `issues.uniq-by-line` and
`run.relative-path-mode`. So is a dotted key in the root or in `linters`: write nested objects. A block under `linters.settings` whose linter does not run (no binding has it on, and it is
none of the five the tool runs by default) is left out of the file, and the answer's notes name it. A block that is no
linter's is refused. The preset also refuses an entry whose key is no linter the
tool can enable, such as a formatter or `typecheck` (`enable.go`).

### Moving from 3.x

1. Write `presets/golangci-lint/settings.json` in the rulebook, `{}` or the settings your hand-kept config holds, with
   none of the refused keys.
2. Then add 5.0.0. It refuses a rulebook without the file.

## A project's exceptions

One form: a row the project adds to `linters.exclusions.rules` in `project.json`. A row has a path that does not match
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

`formatters` in the rulebook's `settings.json` can turn a formatter on with no binding: it adds findings that no rule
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
cannot type-check. A run over the whole project names no file and is one run. A run with a finding at a path outside the
project is "did not run" too.
