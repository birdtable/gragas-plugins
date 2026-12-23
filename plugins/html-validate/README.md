# html-validate

The plugin for [html-validate](https://html-validate.org) 11, from 11.29.0.

3.0.1 names html-validate's script rightly in its manifest. gragas doesn't read that name to start the tool.

- `entries` reads `html-validate --print-config` for one `.html` probe file. A rule's key is its id, as a report's
  `messages[].ruleId` carries it (`no-inline-style`).
- `findings` reads the JSON formatter's report on standard output. With a project's config the run takes the config
  `--print-config` wrote, and does not check where that config is refused (see below). Before the check,
  `--dump-tokens` lists what html-validate reads of each file.
- `preset` writes `.htmlvalidate.mjs`, which a project's config takes with `extends`. It says `root: true`.

The configs read are `.htmlvalidate.json`, `.js`, `.mjs` and `.cjs`. A config may be JavaScript, so the manifest
says `config_loads_code`.

The config is printed from one of the plugin's own, which says `root: true` and extends the project's config, or
`html-validate:recommended` where there is none. With a project's config the check names the printed config, which says
`root: true` and extends nothing; with none it names the plugin's own. So no `.htmlvalidate.*` of a folder above is read.
Nor is one in a folder between that config and a checked file, so a rule it turns off there is still reported.

A file html-validate cannot parse (`parser-error`) ends the run as not run, naming the file.

## Settings of the whole config

`elements` other than `html5` alone, inline ones included, and `aria` change what rules report, so each rule that is on
shows them in its options, as `configElements` and `configAria`. `preset` does not write them, and refuses an entry that holds one, by name.
`entries` and `findings` refuse elements from a file or package, `plugins`, `transform` and a top key it does not know.
A check of a project's config prints it first and takes the printed config, so what it extends is held to the same.
The project's config, and each one it extends by a path or a package, is loaded and walked first. One that holds a
function or a regular expression cannot be printed whole, and the run is refused naming the member. So is a run where
one of them sets `plugins` or `transform` that is not empty, or has an `extends` that is not a list of texts. So is one
where an `extends` name does not load as a config of its own, a name a plugin defines among them, or begins with
`html-validate:` and is no preset of html-validate. No recording has shown yet that a package resolves in the run.

The printed config that the check takes also sets `no-unused-disable` to `off` where the config does not name that rule:
html-validate 11.29.0 crashes on a disable comment where the rule is not loaded.

## What a config can write or leave out

- No config key html-validate documents makes a run write a file. `--fix`, a formatter's output file and `--init` are
  command line options, and a run passes none of them.
- `rules`, `extends` and `elements` change what is reported, and `entries` shows what they come to.
- `plugins` and `transform` can change what is checked. `entries` and a run both refuse them.
- Each `html-validate-disable` comment is reported as a warning, `html-validate-disable`, with its file and line.
- A file html-validate leaves out, as an `.htmlvalidateignore` above the run's folder does, ends the run as not run,
  naming it.

## Not covered

- `--dump-tokens` prints every token. Up to 15 files are listed one a step, and more in 15 groups; where a list passes
  the output cap, the run ends as not run and says so.
- A flat `html-validate.config.*` file is refused, and so is a config over 1 MiB.
- A config that imports a file by a relative or absolute path is refused.
- A fixture is refused where html-validate would read its name as a pattern, or where it is named like a
  `.htmlvalidate.*` config or ignore file. The key `__proto__` is refused anywhere in what `preset` writes.
- Each file is handed over as an absolute path pattern, so where the scratch folder's own path holds a glob character
  every run ends as not run, with "No files matching patterns".

## Setting html-validate up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install html-validate in a folder of its own outside every project, at a version in the plugin's
range (`>=11.29.0 <12.0.0`):

```sh
npm install --prefix /home/me/tools/html-validate html-validate@11.29.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.yaml`). Both paths are absolute:

```yaml
version: 1
tool-paths:
  "/home/me/src/shop":
    "html-validate@11.29.0": "/home/me/tools/html-validate/node_modules/.bin/html-validate"
```

To name it for every project, write the `html-validate@11.29.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
