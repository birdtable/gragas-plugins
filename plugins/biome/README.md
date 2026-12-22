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

## Switched off

- A fixture is refused when the config plainly keeps the linter off it: `linter.enabled`, the language's own
  `linter.enabled`, or a negated path in `linter.includes`.
- `linter.includes` is read as `**`, a path that equals the fixture as written, and a negated path, which leaves
  out a file or a folder in any case of letters. A glob, or a fixture no pattern names in those words, ends a run
  as not run. So does a list that takes a file again below a folder it left out.
- `entries` is unreadable where `linter.includes` or `files.includes`, in any file read, is anything but unset or `**`
  with no negated pattern: a rule that is on for some files only is not told as on.
- A run that fails and reports no finding is not run.
- `entries` is unreadable while a language's linter is off, since Biome lists rules with no language, and when a
  config sets off a rule that Biome lists as on.

## Not covered

- An `extends` that names a package is refused.
- Of Biome's `plugins`, only a `.grit` file named by the root config with a relative path is taken: it is read, placed
  beside the config and run with it. A JavaScript plugin, a folder, a package, an object, a path with `..` or a glob,
  and a plugin named by an extended file are refused. A `.grit` finding is reported under Biome's plugin category,
  never as a built-in rule's. A GritQL pattern only matches: a run never passes `--write`, so a rewrite changes no file. No Biome version that lets one import or call other code
  may enter the version range while the plugin takes these files.
- A nested `biome.json` is refused.
- A config with `overrides` is refused, as is one with a key written twice.
- Biome calls its JSON reporter experimental, so the version range stops before 2.7.
