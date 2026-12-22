# stylelint

The plugin for [Stylelint](https://stylelint.io) 18, from 18.2.0.

- `entries` reads `stylelint --print-config` for one `.css` probe file. A rule's key is its name, as a report's
  `warnings[].rule` carries it (`color-no-hex`). A rule set to `null` is an entry that is off.
- `findings` reads the JSON formatter's report, written with `--output-file`. A file Stylelint ignored, a rule
  option it refused and a fixture the report does not name each end the run as not run.
- `preset` writes `stylelint.config.mjs`, which a project's config takes with `extends`.

A Stylelint config may be JavaScript, so the manifest says `config_loads_code`.

## Not covered

- `overrides` are read as they apply to the `.css` probe alone.
- A config that imports a file by a relative or absolute path is refused.
- A rule of a Stylelint plugin (`scope/name`) is not written into the preset.
