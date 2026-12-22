# Changelog of the golangci-lint plugin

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

- The `merge` operation joins `project.json` into the preset: objects key by key with the project winning a value.
  `linters.enable`, depguard's `deny` and forbidigo's `forbid` are joined. What would take an entry of the preset's
  lists out, or contradict one, is refused by name. A project file sent at another path than `golangci.json` is
  refused.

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
- The placed file sets `run.relative-path-mode` to `gomod`, so a path in it is read from the module's root. A
  `project.json` that sets another mode is refused.
- A run over named files is one run a folder, sixteen a round and at most 48 folders in one read, since golangci-lint
  takes the files of one folder only. More folders are refused.
- A run that failed says golangci-lint's own error text.

**Known limit**

- gragas has the `merge` call since a901d3f03, but no gragas command makes it yet, so until one does, the lines of
  `project.json` do not reach the placed `golangci.json`.
- One answer covers all the folders of a read, so the whole answer is "did not run" where one named file is not
  `.go`, or one folder has type errors alone.

The golangci-lint versions it serves are unchanged: `>=2.15.0 <3.0.0`.
