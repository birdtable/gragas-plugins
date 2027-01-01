# html-validate

The plugin for [html-validate](https://html-validate.org) 11, from 11.29.0.

3.0.1 names html-validate's script rightly in its manifest. gragas doesn't read that name to start the tool.

- `entries` reads `html-validate --print-config` for one `.html` probe file. A rule's key is its id, as a report's
  `messages[].ruleId` carries it (`no-inline-style`).
- `findings` reads the JSON formatter's report on standard output. With a project's config the run takes the config
  `--print-config` wrote, and does not check where that config is refused (see below). Before the check,
  `--dump-tokens` lists what html-validate reads of each file.
- `build` writes `.htmlvalidate.mjs` for each package under `.gragas/presets/html-validate/`, which the package's own
  config takes with `extends`. See below.

The configs read, and compared by `check`, are `.htmlvalidate.json`, `.mjs`, `.cjs` and `.js`, in html-validate's order
(`findConfigurationFiles` in `src/config/loaders/file-system.ts` of v11.29.0). Its flat configs,
`html-validate.config.{mjs,cjs,js,mts,cts,ts}` (`src/flat-config/find-flat-config-file.nodejs.ts`), are another format
and are left out: with one there, `check` compares nothing and says so. A config may be JavaScript, so the manifest
says `config_loads_code`.

The config is printed from one of the plugin's own, which says `root: true` and extends the project's config, or
`html-validate:recommended` where there is none. With a project's config the check names the printed config, which says
`root: true` and extends nothing; with none it names the plugin's own. So no `.htmlvalidate.*` of a folder above is read.
Nor is one in a folder between that config and a checked file, so a rule it turns off there is still reported.

A file html-validate cannot parse (`parser-error`) ends the run as not run, naming the file.

## What `build` writes

The line stands in the package's `.htmlvalidate.json`, `.mjs`, `.cjs` or `.js`, the first of these that is there, and in
a new `.htmlvalidate.json` where there is none. The rules of the project's own config win over the built file's. The
root package's file says `root: true`.

html-validate's config names no files and has no overrides. So these are not done, and are named under `not_done`:

- A rule asked of some files, or exempting some, holds in every file of its package. Where two such sets set one key
  differently, one setting is written (on over off, an error over a warning) and the other rule is named.
- A decision of a folder below a package leaves that folder as the package.
- A changed value that is no options object: an html-validate rule has options and no value. A changed options object,
  which is what `compare` gives, is written as the rule's options. The object is the whole of the rule's options: one
  that is not in it is not set.
- html-validate merges the configs of the folders above, so a package also holds a rule of the root that it does not
  ask. Where the project left out, or put at report, every rule behind that key, the package's file switches it off.
- With a flat `html-validate.config.*` in the project no line is added: html-validate then reads no `.htmlvalidate.*`.

A rule on trial is written at `warn`.

A findings run is given the config and its fixtures alone, so it refuses a config that extends a built file.
`entries` reads the root's config and the root package's built file alone: the plan has that file placed, and the config
and built file of a package below the root are not read.

## Settings of the whole config

`elements` other than `html5` alone, inline ones included, and `aria` change what rules report, so each rule that is on
shows them in its options, as `configElements` and `configAria`. `build` does not write them, and refuses an entry that holds one, by name.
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

html-validate's rules take options and no value: where a line of `compare`'s answer differs in the options alone,
`ours` and `theirs` are the option objects. Where the project sets `aria` or `elements`, the line stays whole, so no
value is offered.

## Not covered

- `--dump-tokens` prints every token. Up to 15 files are listed one a step, and more in 15 groups; where a list passes
  the output cap, the run ends as not run and says so.
- A flat `html-validate.config.*` file is refused, and so is a config over 1 MiB.
- A config that imports a file by a relative or absolute path is refused.
- A fixture is refused where html-validate would read its name as a pattern, or where it is named like a
  `.htmlvalidate.*` config or ignore file. The key `__proto__` is refused anywhere in what `build` writes.
- Each file is handed over as an absolute path pattern, so where the scratch folder's own path holds a glob character
  every run ends as not run, with "No files matching patterns".

## Setting html-validate up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install html-validate in a folder of its own outside every project, at a version in the plugin's
range (`>=11.29.0 <12.0.0`):

```sh
npm install --prefix /home/me/tools/html-validate html-validate@11.29.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "html-validate@11.29.0": "/home/me/tools/html-validate/node_modules/.bin/html-validate"
    }
  }
}
```

To name it for every project, write the `html-validate@11.29.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
