# biome

The plugin for [Biome](https://biomejs.dev) 2.6, from 2.6.11.

- The plan reads `biome.json` or `biome.jsonc` and every file its `extends` reaches by a relative path, one level a
  round, and places them beside the fixtures.
- `entries` reads the "Enabled rules" list of `biome rage --linter`, and the level and options of each rule from the
  config files, a later file over an earlier one. A rule's key is its group and name (`suspicious/noDebugger`).
  A rule a config file switches off is an entry that is off. A rule only a preset or a domain switches on has no
  severity, since Biome prints none.
- `findings` reads the JSON reporter's report. A lint diagnostic's key is its rule's; any other keeps Biome's
  category (`parse`). A fixture Biome left out of its count, such as one the config ignores, ends the run as not run.
- `preset` writes `gragas.jsonc`, which a project's config takes with `extends`.

## Not covered

- An `extends` that names a package, and a config that loads Biome (GritQL) plugins, are refused.
- A nested `biome.json` is refused.
- `overrides` are not read into entries.
- Biome calls its JSON reporter experimental, so the version range stops before 2.7.
