# vale

The Vale plugin. It serves the `prose` target. A rule's key is Vale's `Check`, `Style.Rule`.

## What it reads of a config

One of `.vale.ini`, `_vale.ini`, `vale.ini`, `.config/vale.ini` or `shared.vale.ini`, in plain `key = value` lines:

- before any section: `StylesPath` (a folder inside the project), `Vocab` and `MinAlertLevel`;
- one section, `[*]`, `[*.md]` or `[*.{md,markdown}]`: `BasedOnStyles`, and a line `Style.Rule = YES`, `NO`,
  `suggestion`, `warning` or `error` for each rule it sets.

`gragas explain` and `gragas check` read a project's own config for the keys a rule of the rule book binds. They read no
style, so a rule that `BasedOnStyles` alone turns on has no line in it.

Everything else is refused, because it would take text out of the check (`BlockIgnores`, `TokenIgnores`,
`IgnoredScopes` and the like), run a program over the files (`Transform`, script rules), fetch styles the plugin has
not read (`Packages`), give some files other rules, or is a key the plugin does not know. A line is refused too where
it holds a tab before `#` or `;`, or both signs, as Vale does not read it as it looks. So is a rule that extends
another rule, any file directly in `.vale-config`, and in a vocabulary's folder a `vocab.yml`, a `vocab.yaml` or a
file in a folder below it. A vocabulary the config names needs a file read at its exact name. No folder beside it, and no
`accept.txt` or `reject.txt` in it, may differ by case alone. A folder named as Vale's own style is refused.

A rule that a line turns on has to exist, because Vale passes over one it cannot find without a word. A rule of a
style other than `Vale` needs its file, which is read whether or not the line gives a level, and `Vale` has only
`Repetition`, `Spelling`, and `Terms` and `Avoid` where a vocabulary has a word for them.

The styles have to be in the project: the plugin lists a style's rules from its `.yml` files, so a style that is only
in the user's own folder cannot be listed. Vale runs with `--no-global`, so the user's config is never read. Vale's report has no
count of the files it read.

A `suggestion` is reported as a warning.

A vocabulary of the project changes what every rule reports, so each rule that is on shows the accepted words in its
options, and `Vale.Avoid` the rejected ones too.

A `<!-- vale off -->` comment in a text turns the rules off for what follows it, and the plugin does not report it.

## The built file

The plugin builds `shared.vale.ini` from the entries of every folder: one line for each rule, and no `BasedOnStyles`. A
rule of a style other than `Vale` needs that style in `styles/` beside the file. `Vale.Terms` and `Vale.Avoid` come
from a project's vocabulary, which the plugin does not write, so it refuses them, as it refuses a rule `Vale` does not
have.

An entry may carry its Vale rule in its options, as Vale writes it: `extends`, `message`, `level` and what that kind of
rule takes. The plugin writes it to `styles/<Style>/<Rule>.yml` beside the built file, for every rule whose line is not
`NO`. It takes the kinds that are data: `existence`, `substitution`, `occurrence`, `repetition`, `consistency`,
`conditional`, `capitalization`, `sequence` and `readability`. It refuses, by name, `script`, `spelling`, `metric` and a
rule that extends another, any key a kind does not read or that names a file (`action`, `affix`, `model`), the styles
`Vale` and `config`, and two entries of one rule that differ. An entry takes no value.

It writes one section for every file, so a rule is on in every folder or in none: what a folder asks otherwise is
named as not done. A trial rule, and a rule whose every asking is given a warning, is written as a warning. What is at
report, or waits for a person, is written to `shown.json`.

## Build

From the root of the repository:

```sh
task wasm -- plugins/vale "$PWD/plugins/vale/4.0.0/plugin.wasm"
```

Then write the file's SHA-256 into `4.0.0/plugin.json`.

## A project's own lines

`.gragas/presets/vale/project.ini` holds lines of a Vale config, and is held to what a config is held to. Its section is
`[*.md]`, the built file's, and its value wins over the rulebook's key by key. `StylesPath` is read from the project's
root. `gragas check` names what its lines weaken: a rule's line that reports less, a `Vocab`, whose words pass every
rule, a `StylesPath` other than `styles` for the rules of a style, and `MinAlertLevel = error` for each rule asked at warning,
which Vale then does not run.

With gragas's hook line, vale does not read the project's own config.
