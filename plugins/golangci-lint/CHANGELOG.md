# Changelog of the golangci-lint plugin

## 8.0.0

Since 7.0.5. It is the only version the folder holds.

**Added**

- `report` counts the file of the project's own `golangci-lint run --output.json.path` by rule and file.
- `shown.yml` is a config golangci-lint runs: the rules at report and the values that wait, with every other linter
  off. `gragas` prints the line that runs it (`wiring.run_line_shown`).
- The built `.golangci.yml` is offered at the project's root too (`root_file`), where an editor reads it. Its paths
  count from the repository's root, so it holds the same there.
- Where no `go.mod` covers the project, `gragas` prints no run line or hook line of golangci-lint and asks for no CI
  step of it (`wiring.go_module`).
- `comments` lists the comments of `.go` files that switch a linter off.
- An entry's key may name a formatter. `build` writes it under `formatters.enable`, and the config read runs
  `golangci-lint formatters` beside `linters`.

**Changed**

- `gragas` keeps Go's build cache and golangci-lint's cache between runs, in folders of this plugin, its version and
  the project (`cache_vars`: `GOCACHE`, `GOLANGCI_LINT_CACHE`). The approval of the plugin shows the two names. The
  module cache is not one of them. `gragas cache clear` empties them, which a change of the golangci-lint program at
  one version needs.
- A run loads each config as the plugin writes it, a `.yml` copy with every number as JSON has it (`6.0` is `6`).
- A run is not given a config that names a header template's file (`linters.settings.goheader.template-path`): write
  the template under `linters.settings.goheader.template`.
- A line of `compare` that gives a linter's setting another number has the linter's whole options on both sides, as
  objects.
- A number that switches a check off (`funlen.lines` or `funlen.statements` below 0, `cyclop.package-average` at 0 or
  below) is looser than any limit, and a line with one is not offered to keep.
- The plugin names no warning level, because a finding of any severity fails a run of golangci-lint. The entry of a
  trial rule is written at the level it is bound at, and `not_done` says it fails as an error here. What a project meets: a finding of a trial rule fails golangci-lint's own
  run, and `gragas check` lists it and does not fail on it.
- Two packages may each add depguard rules: rules of different names are joined.

## 7.0.5

Since 7.0.4.

**Changed**

- A run over named files leaves out the files of a module under a folder named `testdata`, where its `go.mod` is
  named, and judges the rest. With every named file left out it is "did not run". The files of any other module below
  the root are linted from the root, where the tool fails them. gragas runs the tool with `go.work` off, so a `go.work`
  holds no module of either kind.
- A `go.mod` named at the root with `.go` files of its module below it alone is judged: the tool reads it from their
  package. With `.go` files of another module alone it is "did not run".

## 7.0.4

Since 7.0.3.

**Changed**

- A `gomoddirectives` finding counts at a named `go.mod`. Below the root its folder is linted; at the root the `.go`
  files named beside it are, and a `go.mod` named without one is "did not run". The tool reads it only where the folder
  is a package of the module the run starts in.
- The plugin takes a pair whose sides are folders of files (`pair_trees`), so an example of a `go.mod` can bring
  the `.go` file the tool needs beside it. Such an example stands at the root, since a folder below it with its own
  `go.mod` is another module.

## 7.0.3

Since 7.0.2.

**Changed**

- `compare` answers a depguard rule of the project's own as `extra`, its `files` and `allow` too: such a rule only
  forbids more. The README says where a rule still reads as not judged.
- The manifest says what golangci-lint cannot do, with the try that showed it: one value of a linter's setting for every
  file.

## 7.0.2

Since 7.0.1.

**Changed**

- A run over fixtures in more than one folder gives each copy of the built file its own name.

## 7.0.1

Since 7.0.0. A build with a large `project.yml` reads it fewer times, and joining a long list costs about the same for
each row. The built files are the same.

## 7.0.0

Since 6.0.0. A major version: the manifest is of plugin contract 4. It is the only version the folder holds.

**Changed**

- The built file leaves out what is below `node_modules`, at any depth: a package from npm may carry Go files.
- `preset` and `merge` are gone, as operations and from the manifest. `build` writes the placed `.golangci.yml`, with
  the project's own `project.yml` (`build.own`) in it, and `compare` reads that file line by line.
- What `preset.readback` declared is `build.readback`. Its defaults also name `linters.exclusions.paths` and
  `formatters.exclusions.paths`: the plugin writes these rows itself, for `node_modules`.
- The built file sets `run.relative-path-mode` to `gitroot`, where 6.0.0 wrote `wd`: its paths are read from the
  repository's root, also in a run started in a module below it. The project's own rows count from it.
- A build refuses a project's file that names a custom linter, as a read and a run do.
- A file belongs to its deepest package: a linter a nested package does not bind is left out in its folder, or
  `not_done` names the rule and the folder. A warning level that cannot be written names every rule it is of.
  A linter that warns in a folder and is an error in a package below it has a severity row for each, the
  deeper one first.
- The plugin answers contract 4 alone.
- golangci-lint holds a linter once, and `not_done` now names each rule that another rule of the linter changes: its
  setting, its changed value, its files, or a trial that fails as an error. A changed value that no entry holds is
  named too.
- `build` answers no notes: a block of `settings.yml` for a linter that no binding has on is left out of the file
  without a word.

## 6.0.0

Since 5.0.0. A major version: the manifest is `plugin.json` of the next contract, and the files have other names. It is
the only version the folder holds.

**Changed**

- The placed file is `.golangci.yml` at the project's root, where it was `golangci.yml` below `.gragas/`.
- The rulebook's `settings.json` is `settings.yml` and the project's `project.json` is `project.yml`, both YAML.
- A merge takes the entries the project's own values complete, and writes each in the place of the preset's entry of its
  key, its severity too. The project's file takes nothing of one out. A block and an entry that hold different keys
  are refused by path.
- The preset writes each binding's `options` into `linters.settings`. Before, it left them out without a word. One key
  with two values is refused by name, and so are blocks of one linter that hold different keys.
- An entry of depguard with no list from the settings or its options is refused by rule and linter, since with none it
  refuses every import that is not of the standard library. So is an entry of another target than source, which was
  left out with a note.
- A finding at a path outside the project, or at its root, keeps the tool's message and has no place. Before, such a
  run was "did not run", which hid every other finding.
- The manifest names golangci-lint's own config files and the comment that turns a finding off.

**What a project changes by hand**

- Rename `project.json` to `project.yml`; its text stays.
- A CI line or a hook with `--config` and the old file's path can drop the flag.

## 5.0.0

Since 4.1.0. A major version: the placed file has a new name. It needs a rulebook release that ships `golangci.yml`: on
rulebook 2.0.0 its preset is not placed, so use 3.1.0 there, the version that release pins. It has the fault too that
5.0.0 mends, through `project.json`. Don't use 4.0.0 or 4.1.0: no rulebook release pins them, and in them the
rulebook's `settings.json` is read that way too.

**Fixed**

- A setting that a linter takes only as a whole number, such as `arguments: [6]` of revive's `argument-limit`, now
  reaches it. Under 3.x and 4.x the placed file was named `golangci.json`, golangci-lint read each number of it as a
  float, and revive did not start at all.

**Changed**

- The placed file is `.gragas/presets/golangci-lint/golangci.yml`, where it was `golangci.json`. Its text is the same
  JSON. The rulebook's `settings.json` and your `project.json` keep their names.
- A file whose keys or strings hold the character U+0085, U+2028 or U+2029 is refused: golangci-lint may read it as a
  line break.

**What a project changes by hand**

- Every place that names `golangci.json` itself, such as a `--config` in a CI line or a hook, or an editor's setting,
  has to name `golangci.yml`: golangci-lint finds neither file by itself. gragas writes its own setting anew.
- `gragas upgrade` takes away a `golangci.json` that nobody changed, and places `golangci.yml`.
- A `golangci.json` that you changed by hand is refused by name on the upgrade, and nothing is planned. Move what you
  changed into `project.json`, move the file away or delete it, and run the upgrade again.
- If you ran 4.0.0's or 4.1.0's file by hand, run `golangci-lint cache clean` once. Without it the tool can report
  nothing where there is something: its cache takes the old reading and the new one for the same settings.

## 4.1.0

Since 4.0.0.

**Changed**

- The placed file sets `run.relative-path-mode` to `wd`: a path in it, and a finding's path, is read from the project
  root. The preset, the merge and a run refuse another mode, `gomod` too: take the key out. To update from 4.0.0, write
  a path for a module below the root with the module's folder.
- A run with a finding at a path outside the project is "did not run".

## 4.0.0

Since 3.1.0. A major version: it refuses a rulebook that has no `presets/golangci-lint/settings.json`.

**Changed**

- The preset is the rulebook's `settings.json` (`preset.inputs`), with `linters.enable` and the severities from the
  bindings and the fixed keys. The keys the bindings and the plugin decide are refused in it by name. A settings block
  of a linter that does not run is left out, with a note.
- What `settings.json` sets is the rulebook's: the merge holds `project.json` to it.
- A row the project adds to `linters.exclusions.rules` needs a bounded `path` and names its linters; for depguard,
  forbidigo, revive and gomodguard_v2, where the rulebook sets them, a `text` or `source` too.
- The preset, the merge and a run refuse `issues.fix` other than false and `run.modules-download-mode` other than
  `readonly` or `vendor`.
- Breaking: the preset and a run refuse `issues.new` other than false, a `new-from-*` that is not empty, `run.tests`
  other than true, `linters.fast-only` other than false, an `output.path-prefix`, a `run.relative-path-mode` other
  than `gomod` and a `run.go` under 1.22 or that is no Go version. A config that set one now gets no run until the
  key is out.
- The config's entries show `linters.exclusions.paths-except` and `presets`, `formatters.exclusions` and `run.go`.
- A run over named files is "did not run", with the file's name, where a build line or the file's name may leave that
  file out of the build: golangci-lint does not read it, and the run read as clean. Such a run now reads the named files
  first, so one read holds 47 folders, not 48, and at most 256 files.
- A preset entry under a linter's name from golangci-lint 1, such as `gosimple` or `vet`, is refused with the name it
  has now. golangci-lint refuses a file that enables one.

**Added**

- The merge joins `linters.exclusions.rules` and gomodguard_v2's `blocked` with the preset's.

**Fixed**

- The preset refuses an entry the tool cannot enable, such as a formatter, `typecheck` or an unknown name. The tool
  refused the whole file for one.

To move from 3.x, write `presets/golangci-lint/settings.json` first, `{}` for no settings, then add 4.0.0.

## 3.1.0

Since 3.0.0. It mends what let a project switch a rule of the rulebook off: in 3.0.0 a list the project wrote replaced
the preset's whole.

**Added**

- `linters.enable`, depguard's `deny` and forbidigo's `forbid` of `project.json` are joined with the preset's. What
  would take an entry of the preset's lists out, or contradict one, is refused by name.

**Changed**

- `entries` answers one entry for each linter, with its settings block in `options`, for a config read with a run or
  with none. A linter and its block were two entries of one key in a config read with no run.
- `linters.exclusions.rules` and `linters.exclusions.paths` are entries. The merge refuses an exclusion that covers
  every path of a linter of the rulebook, and another value for a setting the rulebook holds, a
  `linters.disable` that is no list and a `linters.fast-only`.
- The merge refuses `issues.new`, each `issues.new-from-*`, `run.tests` false, a disable of a standard linter the
  rulebook leaves on, and `linters.default` `none` or `fast`, unless the rulebook's file says the same.
  What the rulebook's file sets under `issues` or `linters.exclusions`, such as a report cap or `generated`, is not
  the project's to change.
- A run reports every finding: it passes `--max-issues-per-linter=0`, `--max-same-issues=0` and
  `--uniq-by-line=false`, where the tool's defaults keep 50 findings of a linter, 3 alike and one a line.
- The placed file sets `issues.max-issues-per-linter` and `issues.max-same-issues` to 0 and `issues.uniq-by-line` to
  false, so a run of that file outside gragas shows every finding too.
- The placed file sets `run.relative-path-mode` to `gomod`, so a path in it is read from the module's root. A
  `project.json` that sets another mode is refused.

**Severity**

- The placed file always sets `severity.default` to `error`. golangci-lint refuses a file with `severity.rules` and no
  default, so it refuses the file 3.0.0 writes once a rule is a warning. A linter that sets a level of its own, as
  `revive` does, is reported at `error` where the rulebook binds it as one.
- The merge refuses another `severity.default` in `project.json`, a `severity` that is no mapping, and a severity row
  that names no linter or one the rulebook has on, unless the rulebook's file holds that row.

**Known limit**

- One answer covers all the folders of a read, so the whole answer is "did not run" where one named file is not
  `.go`, or one folder has type errors alone.

The golangci-lint versions it serves are unchanged: `>=2.15.0 <3.0.0`.

## 3.0.0

Since 2.0.0.

**Breaking**

- The plugin is built for contract 3: its manifest is `manifest.json`, where it was `plugin.yaml`. A gragas that
  speaks contract 2 cannot use it.
- The placed config is `golangci.json`, where it was `golangci.yml`. It is strict JSON, so it carries no mark line
  and no comment naming the rules that bind a linter.
- The preset takes no `settings.yml`. A project's own settings go in `.gragas/presets/golangci-lint/project.json`, so
  settings held in `settings.yml` have to be written again there, as JSON.

**Added**

- The manifest names the config files the tool runs as code.
- The `merge` operation joins `project.json` into the preset: objects key by key with the project winning, and a
  list the project writes replaces the preset's whole. A project file sent at another path than `golangci.json` is
  refused.

**Changed**

- A run over named files is one run a folder, sixteen a round and at most 48 folders in one read, since golangci-lint
  takes the files of one folder only. More folders are refused.
- A run that failed says golangci-lint's own error text.
- A run holds its config to the refusals of the config read. A run also refuses `output.formats.<format>.path` and
  gocritic's `ruleguard` settings, which a read still accepts.

**Known limit**

- gragas does not call `merge` yet, so until it does, the lines of `project.json` do not reach the placed
  `golangci.json`.
- One answer covers all the folders of a read, so the whole answer is "did not run" where one named file is not
  `.go`, or one folder has type errors alone.

The golangci-lint versions it serves are unchanged: `>=2.15.0 <3.0.0`.
