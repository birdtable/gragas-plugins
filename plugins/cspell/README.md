# cspell

The cspell plugin is written on the SDK's `plugin` package, for the `source` and `prose` targets. cspell prints no
effective config, so the plugin reads the project's data config itself (`.json`, `.jsonc`, `.yaml`, `.yml`, with
`cspell` in the name) and the project files it names by `import`, one level deep, laid together as cspell lays them.
An import of a published `@cspell/dict-*/cspell-ext.json` passes, and since it can turn
dictionaries on, the entry lists it under `import` and the preset writes it back. It refuses a JavaScript config or import, any
other package import, a path that leaves the project, and a dictionary at a web address. It
reads keys by an allowlist: a key is carried in the entry, or is listed in `config.go` with why it cannot weaken the
check, or is refused, and so is a key the plugin does not know. The refused ones are `reporters`, `usePnP`,
`pnpFiles`, `overrides`, `languageSettings`, `features` and `failFast`. A config of this tool can load code, so the manifest says `config_loads_code`.

cspell has no id for a check, so there is one entry, `language`, whose value is the language the words are checked
against (`en-GB`) and whose options are the settings that shape the check. A finding is one word, keyed `language`.
The preset op writes `shared.cspell.jsonc`, which `--config {file}` hands the tool and a project's own config names
by `import`, adding its own words.

A run names each fixture by `--file`, so a file the config ignores is passed over. cspell exits 0 then, so a run whose
report does not count every fixture as read, or calls one skipped, did not run: a config with `enabled: false` too. A dictionary package a config imports
(`@cspell/dict-*/cspell-ext.json`) is not read by the plugin. The report is that of
`@cspell/cspell-json-reporter`, which cspell depends on. cspell looks a reporter's package up from the working folder
first, so a run places `gragas-reporter.mjs` and names that: it takes the package from the running cspell's own install,
never from the folder that is checked. The recording is the config round of cspell 10.4.0 over no file, in
the layout `gragas plugin record` writes.
