# commitlint

The commitlint plugin of plugin contract 3. It provides `plan`, `entries` and `preset`.

commitlint resolves the config (`--print-config=json`) and the plugin reads the `rules` of what it prints.

No code of the project is loaded. A script config, a YAML config, and a JSON config whose `extends`, `plugins`,
`parserPreset` or `formatter` names a file are unreadable and said so, never taken for no config. A package named
there is run from the project's installed packages, as any run of the tool does.

The preset writes `body-empty` as data, its value and severity from the rule book's binding.

## Not proven

No run of commitlint stands behind any of this: it is read from the 21.3.0 release's source and documents. There
are no cases, no recordings and no built `plugin.wasm` yet. To be shown by a run:

- the shape of the printed `rules`, and that `extends` is resolved in it;
- what is printed where the project has no config;
- which config files gragas hands to `plan`, and that a shared config is found from `--cwd`;
- the launcher starts under gragas's run on the Node it needs (22.12 or later).
