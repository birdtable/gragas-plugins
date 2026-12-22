# markdownlint

The markdownlint-cli2 plugin is written on the SDK's `plugin` package, for the `source` target. markdownlint prints
no effective config, so the plugin reads the project's data config itself (`.jsonc`, `.json`, `.yaml`, `.yml`), in
key order, as the library applies it: `default`, then each key by MD number, rule name or tag. It reads one config and
the one file it names by `extends`. It refuses a JavaScript config, a `customRules`, `markdownItPlugins`,
`modulePaths`, `outputFormatters` or `fix` option, a config below the root that the tool would apply to some files
alone, and an `extends` that leaves the project. A config of this tool can load code, so the manifest says
`config_loads_code`.

Its entries are keyed by MD number. `rules.txt` lists the rules of markdownlint 0.42.0, the library that
markdownlint-cli2 0.24.0 runs, so the bundle takes that release alone; a test holds the list's digest. The preset op
writes `shared.markdownlint.jsonc`, which `--config {file}` hands the tool and a project's own config names by
`extends`, holding its own changes alone.

A run places `run.gragas.markdownlint-cli2.jsonc`, which turns on the JSON formatter, and names each fixture as a
literal file with `--no-globs`. A finding is keyed by the first of its `ruleNames`, the MD number. So a project
installs `markdownlint-cli2-formatter-json` beside the tool. The recording is the config round of
markdownlint-cli2 0.24.0 over no file, in the layout `gragas plugin record` writes.
