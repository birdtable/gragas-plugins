# biome

The Biome plugin holds how complicated a function may be, with the `noExcessiveCognitiveComplexity` rule of
[Biome](https://biomejs.dev), 2.6.7 up to 2.6.12. It is for the `source` target. Biome is MIT or Apache-2.0.

## The run

`build` writes `run.mjs` and `rules.json` in `.gragas/presets/biome/`, and the run line is
`node .gragas/presets/biome/run.mjs --config-path .gragas/presets/biome/rules.json`: the script takes those words and no
other. Install Biome in the project, at a version in that range:

```sh
npm install --save-dev --save-exact @biomejs/biome@2.6.12
```

A project can hold a named file to a higher number than the rules', in
`.gragas/presets/biome/project.json`:

```json
{"exemptions": [
  {"path": "src/a.ts",
   "number": 34,
   "reason": "why this file is held higher", "exit": "owner/repo#12", "owner": "who answers for it", "expires": "2027-06-30"}
]}
```

All six are required, `number` stands alone on its line, and `path` is a file from the project's root, with no pattern.
`gragas check` names each line as weaker than the rules. Write the lines before the `gragas init` or `gragas upgrade`
that first records Biome's lines: a line added later, or a changed number, is a new line and fails `check`. A renewed
`expires`, or a changed reason, owner or exit, is not shown by `check`: it shows only in the diff of `project.json`. The run
fails once a line has expired, or names a file that is not there.

Files under the project's own `.gragas/presets` are not linted: they are gragas's own. The run lints every `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`, `.mts`, `.cts`, `.vue`, `.svelte` and `.astro` file with `rules.json`
alone. Only the rules a binding names are on: none of Biome's sets, and no formatter or assist.

The run is red where Biome does not read a file, where a tracked file's ending has capital letters, where a file does
not parse, and where a rule's name is not one of Biome's.

## What a release of Biome holds

Biome stops a whole run on a rule name it does not know. Where the project's Biome is older than the rule an entry
names, the built file does not name it, `build` lists each rule that asks for it as not done, `compare` lists it as
missing, and the other rules are checked. The same goes for a rule a later release took away: 2.6.12 has no
`nursery/noArrayForEach`. Releases 2.6.8 to 2.6.12 changed the rules of the `nursery` group only, so a rule of another
group is in every release served.

Of the nursery rules for Tanstack Query and the React compiler, `useTanstackQueryExhaustiveDependencies` is there from
2.6.9, so on 2.6.7 and 2.6.8 it is not held. `useReactCompiler` and `useTanstackQueryStableQueryClient` are in every
release served.

## A project's own Biome file

A `biome.json` or `biome.jsonc` of the project's stays as it is, at the root or below it. This run does not read it, so
it turns no rule off, raises no number and leaves no file out. `compare` says where such a file asks less or more than
the bound rules. A project with no Biome file gets none.

## Entries

An entry's key is a rule written as its group, a slash and its name, as
`complexity/noExcessiveCognitiveComplexity`. That rule's value is the highest complexity a function may have. A rule
at warning, and a rule on trial, is written at Biome's `info`, which fails no run.

An entry's `files` and `exempt` globs are read from the project's root, and what the project decides for a folder changes
no file outside it. Where the plugin cannot tell what a `files` glob reaches in a folder, it checks every file there and
lists the rule as not done.

Where two entries of one key meet in a file, the stricter holds: one that fails over one that does not, then the lower
number. A decision that cannot be carried out for that reason is listed as not done.

## Comments

`biome-ignore`, `biome-ignore-all` and `biome-ignore-start` comments that reach a lint rule are listed.
