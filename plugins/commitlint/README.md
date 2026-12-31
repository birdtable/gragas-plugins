# commitlint

The commitlint plugin of plugin contract 4. It provides `plan`, `entries`, `findings`, `build` and `compare`.

- **The config** is any form commitlint itself reads: a script, JSON, YAML or a `commitlint` key in `package.json`
  or `package.yaml`. commitlint resolves it (`--print-config=json`) and the plugin reads the `rules` of what it
  prints. A config is code, or can load code through `extends`, so the manifest says `config_loads_code`.
- **The manifest names the config files** `check` compares: every name commitlint looks for but `package.json` and
  `package.yaml`, which count with their `commitlint` key alone.
- **The config files alone are placed.** A script that imports another file of the project, and a data config whose
  `extends`, `plugins`, `parserPreset`, `formatter` or `$import` names a file, are unreadable and said so, never
  taken for no config. A package named there is run from the project's installed packages.
- **`ignores` is refused**, for the entries and for a run, which asks for the resolved config first. A message it matches is linted by no rule. commitlint's `defaultIgnores`, on unless the
  config says `false`, passes messages such as merge and revert commits the same way, and is left as it is.
- **`code_configs`** lists the script names commitlint runs, and the files its config loader, cosmiconfig, reads
  settings of its own from on every call: `package.json`, `package.yaml` and `.config/config.*`.
- **A known limit:** an import is found by its specifier in quotes. One in backticks, or built at run time, is not
  seen: the file is then missing in the run, and commitlint fails unless the config catches that itself.
- **A run** hands commitlint each message on stdin. commitlint has no report a program reads, so the plugin places
  one program, `formatter.mjs`, which prints commitlint's report object. A run whose output is not that report did
  not run. A message's `#` comment lines are linted as text.
- **`build`** writes one `.commitlintrc.json` under `.gragas/presets/commitlint/` and asks for one `extends` line in
  the project's own config. A commit message lies in no folder, so the file holds `body-empty` where any package asks
  it, and what a folder or a file list asks is named under `not_done`. A rule at report is listed in `shown.json`. A rule on trial is
  written as a warning.
  Where no rule is held the file is written with no rules, so a config that extends it still loads.
  commitlint itself fails every message of a config that is left with no rule at all (`empty-rules`).
  The project's own rules win over the file's, as commitlint reads `extends`.
- **A config that extends the built file** is read with it. A run of messages is given the config alone, so it refuses
  such a config: run it with the built file as the config, or check the project with commitlint itself.

- **`compare`** answers each config of the project's own with an `unseen` row: the plugin does not compare one.

## Not proven

The recordings are of commitlint 21.3.0 under gragas's run, with a JSON config of three rules: the printed `rules`,
the placed formatter taken by its full path, and the report and exit of a message with errors and of a clean one.
To be shown by a run:

- `extends` resolved in the printed `rules`, and `ignores` where a config sets it;
- what is printed where the project has no config;
- that commitlint's search for a config ends at the scratch folder: with none in the project, one planted above the
  scratch folder and one in the home folder are not read;
- which config files gragas hands to `plan`, and that a shared config is found from `--cwd`.
