# tsc

## 5.0.3

Since 5.0.2.

- TypeScript 7.0.2 is taken beside 6.0.3: the range is `>=6.0.3 <7.1.0`. The install line stays at 6.0.3.
- At 7 the config is read by a second run too, since its `--showConfig` exits 0 for a config it does not take.
- At 7 `build` refuses an option or a value that 7 removed.
- At 7 the exceptions follow its reading of `null` and of hidden files.

## 5.0.2

Since 5.0.1.

- `report`: the diagnostics of a report of `tsc --pretty false --extendedDiagnostics`, counted by file under the
  entry `strict`.
- A rule left out of a whole package is not in `tsc.shown.rsp`, neither at report nor as a value that waits.
- `not_done` names the folders below a package where a rule at report is left out and the second file runs it.
- The manifest gives the line that runs a package's own `tsconfig.json` (`wiring.run_line_config`). A `gragas`
  without the `run-line-config` feature refuses the plugin.

## 5.0.1

Since 5.0.0.

- A rule at report has its option said in the built file neither on nor off. A rule left out has its option set the
  other way, and `not_done` names a rule at report whose option that turns off.
- The refusal of a config that extends a file git does not track says what to do: add the file to git, then
  check again.
- Built on gragas-plugin-sdk at commit 3b464163.
- `tsc.shown.rsp` is a response file for each package that has a rule at report or a value
  that waits: its `tsconfig.json` and the options, which `tsc` runs. `gragas` prints the line
  (`wiring.run_line_shown`).
- Added: `comments` lists the directives by which source files silence `tsc`.
- The manifest says why there is no `report`.
- `compare` counts `strictBuiltinIteratorReturn` set false against `strict`, and no longer `alwaysStrict`, which
  TypeScript 6 does not turn on with it.
- Added: each entry of a config read says the files that the config's `include`, `files` and `exclude` leave out, and
  the hidden ones that tsc's wildcards skip. A second `tsconfig*.json` beside `tsconfig.json` is not read, and makes
  that answer partial, as does a base from a package where no `include` stands. It needs a gragas with `entry-except` and `read-names`.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.

## 5.0.0

Since 4.0.0.

- The manifest is of plugin contract 4 and provides `compare`. `tsconfig.json` takes in the built one, so there is no
  `build.own`.
- `build.readback` says the plugin places no severity: a compiler option has none.
- `compare` reads the text of the project's configs, comments and trailing commas as `tsc` reads them, and holds each option
  a config sets to the rules, at its line. It needs no run of `tsc`.
- There is no preset file to extend any more: `build` writes one `tsconfig.json` for each package and gives the line,
  `"extends": "./.gragas/presets/tsc/tsconfig.json"` at the root, where 4.0.0 had
  `"<package>/presets/tsc/tsconfig.json"`. Change the line. What the files cannot carry out is named under `not_done`.
- A run takes that line, and a config that holds it is read for its rules, at the root and in a package below it, where the built file is in git.
- A config read ends for a project whose `tsconfig.json` names its sources by `include`, where it stopped with
  `TS18003: No inputs were found`. The read prints a config of the plugin's own that extends the project's and names one
  empty file.
- A config read takes a config with `references`, and a failed one gives the words of tsc.

## 4.0.0

Since 3.1.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The manifest names the tool's config file and the comments that turn a finding off.

The preset refuses an entry it cannot write (another target, or one of two that set a key otherwise), by name, where
it left it out with a note.

A run over source files, as `gragas prove` hands them, runs `tsc` on the sent config, not on a file.

## 3.1.1

Update from 3.0.0.

- A preset that sets `noCheck` is refused. In a config, the run's `--noCheck false` wins over it.
- A run emits nothing, and its build info goes to the scratch folder.
