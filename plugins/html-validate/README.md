# html-validate

The plugin for [html-validate](https://html-validate.org) 11, from 11.29.0.

- `entries` reads `html-validate --print-config` for one `.html` probe file. A rule's key is its id, as a report's
  `messages[].ruleId` carries it (`no-inline-style`).
- `findings` reads the JSON formatter's report on standard output.
- `preset` writes `.htmlvalidate.mjs`, which a project's config takes with `extends`. It says `root: true`.

The configs read are `.htmlvalidate.json`, `.js`, `.mjs` and `.cjs`. A config may be JavaScript, so the manifest
says `config_loads_code`.

## Settings of the whole config

`elements` other than `html5` alone, inline ones included, and `aria` change what rules report, so each rule that is on
shows them in its options, as `configElements` and `configAria`. `preset` does not write them, and says so in a note.
`entries` refuses elements from a file or package, `plugins`, `transform` and a top key it does not know.

## Not covered

- A flat `html-validate.config.*` file is refused.
- A config that imports a file by a relative or absolute path is refused.
- A fixture is refused where html-validate would read its name as a pattern, or where it is named like a
  `.htmlvalidate.*` config or ignore file. The key `__proto__` is refused anywhere in what `preset` writes.
- A project config that neither says `root: true` nor extends the preset also takes a `.htmlvalidate.*` found in a
  folder above.
- Each file is handed over as an absolute path pattern, so where the scratch folder's own path holds a glob character
  every run ends as not run, with "No files matching patterns".
- Settings for one kind of file are read as they apply to the `.html` probe alone.
