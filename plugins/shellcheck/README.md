# shellcheck

The plugin for ShellCheck 0.12. `build` writes `run.sh`, and a project's run is `sh .gragas/presets/shellcheck/run.sh`.
`git`, `awk`, `xargs` and `shellcheck` 0.12 must be on the PATH; another minor of ShellCheck ends the run red.
Windows is not served: the plugin has not been run on it.

## Which files it lints

Every regular file that git tracks and whose name ends in `.sh`, `.bash`, `.bats`, `.dash`, `.ksh` or `.envrc`, and
every other whose first line names `sh`, `bash`, `dash`, `ash`, `bats`, `ksh`, `ksh88`, `ksh93`, `oksh` or `busybox`,
through `env` too. The run prints the release of ShellCheck it started, and how many files it took by each.

A file whose first line names `zsh`, `fish` or `csh` is printed as not judged. One that names another shell ending in
`sh` is red. A run that finds no shell file says so and ends
green. One where git tracks no file, or git or a file could not be read, is red.

## Entries

- `severity`: `error`, `warning`, `info` or `style`. Every finding from that level up is reported.
- A code, such as `SC2068`: reported at any level. The code of an optional check switches the check on. A code that is
  off is not reported.
- A script ShellCheck cannot read, or one for a shell it refuses, is red with codes alone too. The codes that say so,
  `SC1070` to `SC1073`, `SC1088` and `SC1089`, cannot be off. A `zsh` script under one of the endings above is red by
  them: without that ending, its first line has it printed as not judged.

## Directives

A `# shellcheck disable=` for one command stands. One above a file's first command, and one for `all` or for a range,
is red.

## What a run reads

The run takes its flags from `run.sh` alone: no `.shellcheckrc`, no `.editorconfig` and no `SHELLCHECK_OPTS`.
`compare` says how a project's rc file at the root stands against the entries.

An example given to `gragas prove` is linted with the flags of `run.sh`. Which files a project's run takes is not
proven by an example.
