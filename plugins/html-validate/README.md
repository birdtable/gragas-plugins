# html-validate

The plugin for [html-validate](https://html-validate.org) 11, from 11.29.0.

- `entries` reads `html-validate --print-config` for one `.html` probe file. A rule's key is its id, as a report's
  `messages[].ruleId` carries it (`no-inline-style`).
- `findings` reads the JSON formatter's report on standard output.
- `preset` writes `.htmlvalidate.mjs`, which a project's config takes with `extends`.

The configs read are `.htmlvalidate.json`, `.js`, `.mjs` and `.cjs`. A config may be JavaScript, so the manifest
says `config_loads_code`.

## Not covered

- A flat `html-validate.config.*` file is refused.
- A config that imports a file by a relative or absolute path is refused.
- Settings for one kind of file are read as they apply to the `.html` probe alone.
