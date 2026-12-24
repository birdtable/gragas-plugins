# commitlint

The commitlint plugin of plugin contract 3. It provides `plan`, `entries`, `findings` and `preset`.

- **The config** is any form commitlint itself reads: a script, JSON, YAML or a `commitlint` key in `package.json`
  or `package.yaml`. commitlint resolves it (`--print-config=json`) and the plugin reads the `rules` of what it
  prints. A config is code, or can load code through `extends`, so the manifest says `config_loads_code`.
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
- **The preset** writes `body-empty` as data, its value and severity from the rule book's binding.

## Not proven

No run of this plugin stands behind any of this: there are no cases, no recordings and no built `plugin.wasm` yet.
To be shown by a run:

- the printed `rules`, with `extends` resolved in them, and `ignores` where a config sets it;
- what is printed where the project has no config;
- that commitlint's search for a config ends at the scratch folder: with none in the project, one planted above the
  scratch folder and one in the home folder are not read;
- which config files gragas hands to `plan`, and that a shared config is found from `--cwd`;
- that `--format` takes the placed file by its full path;
- the launcher starts under gragas's run on the Node it needs (22.12 or later).
