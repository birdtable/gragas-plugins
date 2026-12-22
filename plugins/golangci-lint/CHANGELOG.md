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
