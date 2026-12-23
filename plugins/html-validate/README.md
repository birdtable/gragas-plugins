# html-validate

The plugin for [html-validate](https://html-validate.org) 11, from 11.29.0.

- `entries` reads `html-validate --print-config` for one `.html` probe file. A rule's key is its id, as a report's
  `messages[].ruleId` carries it (`no-inline-style`).
- `findings` reads the JSON formatter's report on standard output. With a project's config it reads the printed config
  before it, and does not check where that config is refused (see below).
- `preset` writes `.htmlvalidate.mjs`, which a project's config takes with `extends`. It says `root: true`.

The configs read are `.htmlvalidate.json`, `.js`, `.mjs` and `.cjs`. A config may be JavaScript, so the manifest
says `config_loads_code`.

Every run names a config of the plugin's own, which says `root: true` and extends the project's config, or
`html-validate:recommended` where there is none. So no `.htmlvalidate.*` of a folder above is read.
Nor is one in a folder between that config and a checked file, so a rule it turns off there is still reported.

A file html-validate cannot parse (`parser-error`) ends the run as not run, naming the file.

## Settings of the whole config

`elements` other than `html5` alone, inline ones included, and `aria` change what rules report, so each rule that is on
shows them in its options, as `configElements` and `configAria`. `preset` does not write them, and says so in a note.
`entries` and `findings` refuse elements from a file or package, `plugins`, `transform` and a top key it does not know.
A check of a project's config prints it first, so what it extends is held to the same. A JavaScript config that answers
the print and the check differently is not seen.

## What a config can write or leave out

- No config key html-validate documents makes a run write a file. `--fix`, a formatter's output file and `--init` are
  command line options, and a run passes none of them.
- `rules`, `extends` and `elements` change what is reported, and `entries` shows what they come to.
- `plugins` and `transform` can change what is checked. `entries` and a run both refuse them.
- A run reports nothing where an `html-validate-disable` comment switches a rule off, and does not say so.

## Not covered

- A flat `html-validate.config.*` file is refused.
- A config that imports a file by a relative or absolute path is refused.
- A fixture is refused where html-validate would read its name as a pattern, or where it is named like a
  `.htmlvalidate.*` config or ignore file. The key `__proto__` is refused anywhere in what `preset` writes.
- An `.htmlvalidateignore` in a folder above the run's is obeyed, and the report doesn't say so.
- Each file is handed over as an absolute path pattern, so where the scratch folder's own path holds a glob character
  every run ends as not run, with "No files matching patterns".
- Settings for one kind of file are read as they apply to the `.html` probe alone.
