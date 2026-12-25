# markdownlint-cli2

The markdownlint-cli2 plugin is written on the SDK's `plugin` package, for the `source` target. markdownlint prints
no effective config, so the plugin reads the project's data config itself (`.jsonc`, `.json`, `.yaml`, `.yml`), in
key order, as the library applies it: `default`, then each key by MD number, rule name or tag. It reads one config and
the one file it names by `extends`. It reads options by an allowlist: `config` is
carried as the entries, `config.go` lists the ones that cannot weaken the check, and every other is refused, an
unknown one too: among them `customRules`, `markdownItPlugins`, `modulePaths`, `outputFormatters`, `fix`,
`overrides`, `ignores`, `globs`, `frontMatter` and `noProgress`. A rules object's key that names no rule is refused. It also
refuses a JavaScript config, a config below the root that the tool would apply to some files
alone, an `extends` that leaves the project, and a `.markdownlint-cli2` file that is not the main config under one of
the two names the tool finds by itself, since `extends` would read it as a rules object and drop its rules. A second
config under any name the tool finds by itself is refused too: the tool would not lay it as `extends` says. A config of
this tool can load code, so the manifest says `config_loads_code`.

Its entries are keyed by MD number. `rules.txt` lists the rules of markdownlint 0.42.0, the library that
markdownlint-cli2 0.24.0 runs, so the bundle takes that release alone; a test holds the list's digest. The preset op
writes `shared.markdownlint.jsonc`, which `--config {file}` hands the tool and a project's own config names by
`extends`, holding its own changes alone. That file says `"default": false` and then the bound entries: it turns on
the rules an entry names and no other, so a project gets no rule of the library under no rule id, line length among
them. A project's own config is read as markdownlint reads it.

No config that passes writes a file: `fix` and `outputFormatters` are refused. A config can hide a finding by turning a
rule off or by loosening a rule's options, and the entries show both. A `markdownlint-disable` or
`markdownlint-configure-file` comment in a checked file can hide findings too, and no entry shows it; `noInlineConfig`
turns those comments off.

A run places `run.gragas.markdownlint-cli2.jsonc`, which turns on the JSON formatter, and names each fixture as a
literal file with `--no-globs`. A finding is keyed by the first of its `ruleNames`, the MD number. So a project
installs `markdownlint-cli2-formatter-json` beside the tool. A run that does not print that it linted as many files as it was given did not run. The recording is the config round of
markdownlint-cli2 0.24.0 over no file, in the layout `gragas plugin record` writes.

## Setting markdownlint-cli2 up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install markdownlint-cli2 in a folder of its own outside every project, at a version in the plugin's
range (`>=0.24.0 <0.24.1`):

```sh
npm install --prefix /home/me/tools/markdownlint-cli2 markdownlint-cli2@0.24.0 markdownlint-cli2-formatter-json@0.0.10
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.yaml`). Both paths are absolute:

```yaml
version: 1
tool-paths:
  "/home/me/src/shop":
    "markdownlint-cli2@0.24.0": "/home/me/tools/markdownlint-cli2/node_modules/.bin/markdownlint-cli2"
```

To name it for every project, write the `markdownlint-cli2@0.24.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
