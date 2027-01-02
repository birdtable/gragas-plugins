# stylelint

The plugin for [Stylelint](https://stylelint.io) from 17.16.0, and 18.

- `entries` reads `stylelint --print-config` for one `.css` probe file. A rule's key is its name, as a report's
  `warnings[].rule` carries it (`color-no-hex`). A rule set to `null` is an entry that is off.
- `findings` reads the JSON formatter's report, written with `--output-file`. A file Stylelint ignored, a rule
  option it refused, a parse error and a fixture the report does not name each end the run as not run.
- A run prints the config first and checks with what was printed. It ends as not run where the print sets `quiet`,
  `fix` or `cache` (or another key that hides a finding), fails, or cannot hold the whole config. It then names the
  member: a function, a regular expression or a class instance in a JavaScript config; anything but `files` and `name`
  in an override of a JavaScript config; a `customSyntax` or `plugins` in an override of a JSON or YAML one.
- `build` writes `.gragas/presets/stylelint/stylelint.config.mjs`, one more below it for each package in a folder, and
  asks for the line that has the project's own config read it (below).

The configs read, and compared by `check`, are `.stylelintrc`, `.stylelintrc.{json,yaml,yml,js,cjs,mjs}` and
`stylelint.config.{js,cjs,mjs}`, in Stylelint's order (`getDefaultSearchPlaces` in `src/defaults.ts` of cosmiconfig
v10.0.1, which `lib/createStylelint.mjs` of Stylelint 18.2.0 searches with). Two kinds of name Stylelint also looks for
are left out. With `.stylelintrc.ts`, `stylelint.config.ts` or a `.config/stylelintrc*`, `check` compares nothing and
says so. The `stylelint` key of `package.json` is not read, and nothing says it was passed over.
A config may be JavaScript, so the manifest says `config_loads_code`.

A `stylelint-disable` comment (also `-line` and `-next-line`) switches a rule off where it stands. No entry shows it:
`reportDescriptionlessDisables` reports one without a description, and with `ignoreDisables` a run reports as if no comment stood there.

## What `build` writes

Each built file holds the rules bound in its folder. The line is `extends`, a list, in the folder's Stylelint config
where gragas hands `build` one, and otherwise in a new `.stylelintrc.json`. Where the project already keeps its config
under another name, add the `extends` there instead, or carry its settings over: Stylelint reads one config in a folder.

- A rule whose entry holds in some files is an override with those `files`; exempt files take a later override that
  puts back what holds in every file. Stylelint resolves the globs of an extended file against the folder of the config
  that extends it, and `build` writes them so.
- A rule left out of some folders, or at report there, is switched off for them by an override. A rule at report is
  also listed in `stylelint.shown.json`, which Stylelint never loads.
- Two sets of files can hold one key, each for another rule. An override cannot name the files of one without those of
  the other, so the key is switched off only where no set holds it. Elsewhere it stays on, and the rule that wanted it
  off is under `not_done`, as is a rule whose setting another set's override or a folder's takes the place of.
- An override takes the place of the whole of a shared setting (below), so the override of some files holds the parts of
  every file too.
- What cannot be said is named under `not_done`: another value within a folder for a rule that holds in some files
  only, a warning level for one part of a shared setting, and a folder that leaves nothing of its own to write, which
  Stylelint then reads with the config above it. Of a shared setting also: two sets of files that may overlap, where the
  later one's parts hold alone; a part for some files that states another value or severity than one for every file;
  and a folder where a part cannot be left out, changed or kept within its files.

A findings run whose config is the built file itself runs Stylelint with that file, so its overrides apply. The file is
taken as built only in the shape `build` writes: the mark's line, then `export default` of JSON with `rules`,
`overrides` and `reportDescriptionlessDisables`. Any other config is printed first, as below.

`entries` reads a built file with `overrides`, of the root or of a package below it. The print is of one `.css` file and
holds only the overrides that file is among, so what holds in every file is read from the built file's own rules, and
each override is an exception of the entries it sets: its `files`, read from the folder of the config as the file has
them, and what holds there. A glob that climbs out of that folder takes no file below it and is left out, with the
exception where no glob is left. gragas reads no backslash, bracket or brace in a glob: a folder such as `app/(shop)` is
said without its backslashes, and an exception whose glob needs one of those, or with more than 1024 globs, says only
that the entry is set otherwise, at `overrides`. An entry that only overrides set is off outside them. The exceptions
stand in the file's order. Where an entry has options and an override's setting has none, that exception says `{}`. An
entry with more than 1024 says only that it is set otherwise, at `overrides`.

`plan` reads the built file of the root for a config that names it, so `entries` lists what it brings. A findings run is
given the config and its fixtures alone, so it refuses a config that extends a file under `.gragas/presets/stylelint/`,
by name: run it with the built file as the config, or check the project with Stylelint itself. The project's own
Stylelint runs read the line as usual.

The line in a package's folder names `.gragas/presets/stylelint/<folder>/`, which `plan` does not read, so `entries`
cannot print that package's config and fails. The package's built file itself is read.

## One setting, several rules of a book

`declaration-property-value-disallowed-list` and `declaration-property-value-allowed-list` are each one object of
properties and their values. An entry with a key `<rule>:<name>` owns a part of it: its `value` is that object with its
own properties, and it names its rule ids.

- `build` merges the parts into the one setting and writes the setting's `message`, which lists each name, its rule
  ids and its properties. A finding carries that message and goes to the names that list its property.
- A read gives the named entries back from the message. A property that no name lists stays under the rule's own key.
- One property stated with two values is refused, naming both entries, and so are parts with two severities, a part
  beside the rule set whole, and a part with options.
- A part that is off is left out, and so is a part on trial beside an enforced one, each with a note.
- A waiver comment disables the whole Stylelint rule, so it takes the rule's name, without the part's.

`reportDescriptionlessDisables` is an entry too: it has no value, and reports a disable comment with no description.

Where a line of `compare`'s answer differs in the value alone, `ours` and `theirs` are the values; where severity or
options differ too, each is an object that says them. An override whose patterns name whole folders is said by the
line's folders. The folders are from the project's root, and such a line has no line number: gragas records it for each
folder, so an override widened to another folder is new.

A list option named `ignore…` has a direction, by set: a list that holds fewer of the same names is stricter, one that
holds more is looser. Other names, or a `/regex/` that differs, give none.

## Rules one major version lacks

Stylelint 17 lacks `at-charset-rule-no-invalid`, `declaration-property-custom-property-allowed-list`,
`value-no-invalid` and `value-type-custom-property-required-list`, and a config that names one makes every file red.
`build` leaves such an entry out there and names its rules under `not_done`. The same holds from 18.0.0 on for
`declaration-block-single-line-max-declarations`, which 18 dropped.

## Counting a run's report

`report` counts the warnings of a project's own run, written with `--formatter json`, by rule and file. A rule no entry
names, or one the version lacks, is listed as unknown. A file that did not parse counts for no rule.
A report in which Stylelint refused an option is refused: that rule judged nothing.

## Not covered

- A rule whose secondary options in the project's own JavaScript config hold a function loses it in `--print-config`,
  so the entry doesn't show it, and a run of that config ends as not run.
- A function in a named package's secondary options is dropped without a name.
- A JavaScript config is walked once, as the object its file gives when it is loaded; a config that gives Stylelint
  another afterwards is not caught, and its files are then checked with the printed config.
- An override of a config that is not a built file and that sets or switches off a rule is refused, naming the rule. `entries` takes one
  that only gives a `customSyntax`. A JavaScript config is read as text: wherever the word `overrides` stands in it, a
  comment too, what follows must be a list written in place, whose objects give `files`, `name` and `customSyntax` as
  literal text, or the config is refused. A whole quoted name that ends in `-overrides`, as a rule's may, is not that
  word.
- A run ends as not run where an object under `extends` has `overrides` of its own, and `entries` refuses such a JSON
  or YAML config.
- Of a config that is not a built file, an entry is the rule as it applies to one `.css` file: what a package or an imported config under `extends` overrides
  for other files is in no entry.
- A config that names a package in `extends` is checked only when the package resolves in the run, and up to 16
  files; else it ends as not run. The config is then printed for each file too, and a print
  that differs from the `.css` probe's ends the run as not run, naming the file.
  In a JavaScript config the word `extends` is not counted in a comment or a text without a `{`, unless the file holds
  a `/` that opens no comment (as a pattern does), a template with `${`, `<!--`, `-->` or a part left open.
- A config that extends another file of the project ends as not checked: that file is not there.
- `entries` refuses `quiet`, `fix`, `cache`, `configurationComment`, `languageOptions`, `referenceFiles` and a top key it
  does not know: each changes what is reported or written and stands in no entry. A `false` `quiet`, `fix` or `cache`
  passes, and so do `customSyntax` and the `report*` keys: the latter only add findings, about disable comments.
- `cache` writes `.stylelintcache` in the run's working folder; `cacheLocation` and `cacheStrategy` pass, being read from
  the command line alone.
- `validate` passes: a config's `validate: false` has no effect on a run, since the command line's own value is
  written over it.
- A fixture whose name holds a brace is refused, and so is the key `__proto__` anywhere in what `build` writes.
- A config that imports a file by a relative or absolute path is refused.
- A rule of a Stylelint plugin (`scope/name`) makes `build` refuse the whole build.
- `rank` is not provided.
- A config over 1 MiB is refused.

## Setting Stylelint up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install Stylelint in a folder of its own outside every project, at a version in the plugin's
range (`>=17.16.0 <19.0.0`):

```sh
npm install --prefix /home/me/tools/stylelint stylelint@18.2.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "stylelint@18.2.0": "/home/me/tools/stylelint/node_modules/.bin/stylelint"
    }
  }
}
```

To name it for every project, write the `stylelint@18.2.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
