# tsc

The TypeScript compiler plugin, the SDK's `declarative` one over `adapter.yaml`, for TypeScript 6.0.3 and later, below
7.0.0. It extends: the config holds `"extends": "<package>/presets/tsc/tsconfig.json"`, and the installed build is read
from the package's `package.json` through the manifest's `locate`. The manifest's answer is held by `answers_test.go`.

An entry is a member of `compilerOptions`, keyed by the option's name. The plugin reads the effective options from
`tsc --showConfig -p <config>`. A run is `tsc -p <fixtures> --pretty false`, and tsc's exit codes 0, 1 and 2 count as a
run. A finding is a diagnostic line that names a file, a line and a column, `path(line,column): error TSnnnn: message`.
The answer is that the tool did not run, with the line, where a line holds `error TSnnnn:` and is not read as a finding,
such as a diagnostic that names no file; and where tsc exits 1 or 2 and no finding is read.

An example project whose own tsconfig leaves one of its files out (`include`, `files` or `exclude`) still counts as run:
the plugin is given only the folder, so it cannot tell that a file was not read.

It refuses:

- a config path that is not a plain relative path inside the project, and a config file that is not JSON;
- an `extends` that names a file path (one that starts with `.` or `/`), since the run places only the config. An
  `extends` of a package name is let through;
- `references`, since each one is another project;
- `compilerOptions.plugins`, which is code the run would load.

The last three are read only from a config that is plain JSON. One with comments is left to tsc.

## What works today

- `gragas check` reads the `tsconfig.json` at the repository's root through this plugin and compares its effective
  options with the rules that bind tsc. A `tsconfig.json` in another folder is not read.
- `gragas preset` writes the preset `tsconfig.json` from the rulebook's bindings.
- `gragas prove` runs the rules' example pairs with that preset. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.

## What the preset refuses

An entry's key is a compiler option of TypeScript 6.0.3 that a tsconfig can set; `options.txt` lists them, from the
compiler's `optionDeclarations`, and moves with the pin. Any other key is refused by name, whether it is misspelled,
limited to the command line, or added by a newer TypeScript. An entry with options of its own is refused too: a
compiler option is its value alone. `tsc --showConfig` never prints `all`, `init`, `pretty`, `project` or `version`
back, so an entry for one of these five is written and never shown.

The preset is one file, `tsconfig.json`.
