# golangci-lint

The golangci-lint plugin. It does not extend: it places `golangci.json` (under `.gragas/presets/golangci-lint/`), and the setting is
`golangci-lint run --config <the placed file>`. The tool reads a JSON config (see
https://golangci-lint.run/docs/configuration/file/, which lists a JSON file, `.golangci.json` by default, beside the YAML, TOML and HCL forms).

From v0.2.0 gragas reads `project.json`: it hands the file to the plugin's merge, and the placed `golangci.json` holds the
rulebook's settings with the project's joined to them. A file that the merge refuses is not joined, and the refusal says
why.

The placed file sets `run.relative-path-mode` to `gomod`, so a path in it is read from the module's root and not from the
file's own folder below `.gragas/`. A `project.json` that sets another mode is refused.

It also sets `issues.max-issues-per-linter` and `max-same-issues` to 0 and `uniq-by-line` to false, so a run of the
placed file shows every finding.

The preset is strict JSON with no mark comment and no settings input: gragas merges the project's own
`project.json` into it with the plugin's `Merge`, and the merge reads JSON only. Objects join key by key, the project
winning a value. The rulebook's lists hold their entries whatever the project writes (`lists.go`):

- `linters.enable`, depguard's `deny` and forbidigo's `forbid` are joined, the rulebook's entries first.
- Any other list of the preset is taken only where it starts with the preset's entries, in order.
- A `linters.disable` of an enabled linter, a `deny` or `forbid` row written again with other content, and another
  `allow`, `files` or `list-mode` on a depguard rule of the preset are refused, naming what would be lost.

The preset always sets `severity.default` to `error` (`severity.go`), which golangci-lint needs beside `severity.rules`.
The merge refuses another default, a `severity` that is no mapping, and a row of the project's that names no linter or
one the rulebook has on, since the first row that matches wins.

Beside its lists, the merge refuses what would switch off or hide what the rulebook holds (see Entries); what else a
project adds is taken.

Turn a rule off by gragas's exemption or rung. The engine sends `project.json` to the merge at the path of the
manifest's `merge.file`, `golangci.json`; the merge refuses a project file at any other path (`merge.go`).
Its standard rule set is `standard.yaml`, folded into the project's entries by `fold.go`. The manifest's answer is
held by `answers_test.go`, its cases by `cases_test.go`, and the merge by `merge_test.go`, `lists_test.go` and the
goldens of `3.1.1/testdata/golden`.

## Entries

One entry for each linter, on or off, with its `linters.settings` block in `options`, and one, on, for each block that
is no linter's. The block is written as the tool reads it, keys lower-cased and a dotted key as the nested one
(`options.go`), so a lost `deny` or `forbid` row is a difference of the linter's entry. `linters.exclusions.rules` and
`linters.exclusions.paths` are entries of their own, with their rows in `options`, and so is
`linters.exclusions.generated` where it is written.

The project's file may exclude a linter of the rulebook by a path that is not every path, and may set what the
rulebook's file does not hold. Refused by name: a row with no `path`, or one whose regexp matches all of four probe
paths, `paths-except`, the tool's `presets`, and another value for a setting of the rulebook's (`exclusions.go`),
and a `linters.disable` that is no list or a `linters.fast-only` other than false (`lists.go`). So is what hides the
rulebook's findings, where the rulebook's file says otherwise: `issues.new` and each `new-from-*`, `run.tests` false,
a disable of a linter on by the tool's default, and `linters.default` `none` or `fast`.
The preset refuses an entry under a linter's name from golangci-lint 1 (`plugin.go` lists them), and names the one to
use, since golangci-lint refuses a file that enables one.
A disable of `gosimple` or `stylecheck` counts as one of `staticcheck`, and what the rulebook's file sets under `issues`
or `linters.exclusions` is not the project's to change: its report caps and `generated` among them. `issues.new` false
and an empty `new-from` key hide nothing and are taken.

## Refused configs

A config that names a custom linter is refused, in a read and in a run (`plugin.go`). A run also refuses
`output.formats.<format>.path` and gocritic's `ruleguard` settings, which a read accepts (`runOnly`). The manifest's
`config_loads_code: false` rests on these, so read the tool's loader again when `tool_versions` grows.

## A run over named files

golangci-lint takes named files of one folder only, and only `.go` files, so the plan runs it once a folder
(`run.go`): sixteen steps a round, three rounds, the first of them a read of the named files, so at most 47 folders and
256 files, and more are refused.

The tool does not read a file its build leaves out, and says nothing of it. So a run is "did not run", with the file's
name, unless the file's name and build lines put it in the build (`build.go`). A tag of `run.build-tags` counts as set
and any other tag of your own as unset. The run's system and Go version are not known to the plugin, so a line or a file
name that turns on them is "did not run" too, as is a `_test.go` file where `run.tests` is false.
A file with `//go:build go1.22` is such a file, though most Go versions build it. The findings answer
holds one
`ran` for all the runs. It is false where a named file is not `.go`, where a run failed (the answer then says the tool's
own error text), and where a folder has `typecheck` findings alone, since the tool runs no other linter over code it
cannot type-check. A run over the whole project names no file and is one run.

## Not yet tested at the pinned gragas

`gragas plugin test` has not been run on the 3.1.1 bundle at the gragas commit that `gate/pins.conf` names. The first run is
CI's plugins job; take this section out once it has passed.
