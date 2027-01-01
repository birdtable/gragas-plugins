# spectral

The Spectral plugin lints OpenAPI documents, for the `api-spec` target. It takes `@stoplight/spectral-cli` 6.17, from 6.17.1. The
rules of `spectral:oas` its entries list (`rules.go`) are those of `@stoplight/spectral-rulesets` 1.23.1, and the three
codes of Spectral's own those of `@stoplight/spectral-core` 1.24.1. The command line asks for both by a range, so the
wiring installs all three at exact versions, and every round first runs Spectral with a ruleset of the plugin's that
has it name the functions it loaded and each rule with its `recommended` and severity. A name more or less than
listed, another default or severity, or no `unrecognized-format` for a
document of no known format, is "did not run". The severity of `unrecognized-format` itself is not compared.
Another release with the same names, defaults and severities is not told apart.
A fragment of an OpenAPI document, one with no `openapi` or `swagger` field, is "did not run" under the built ruleset.
A ruleset named `gragas-spectral-guard.json` or `.mjs` is refused: the plugin places its own files there.

It reads one ruleset, in YAML or JSON.
Spectral reads a ruleset with its own parsers and drops their errors, so one they could read otherwise is refused: a
`.json` file that is not strict JSON; a `<<` key, quoted or not; a `__proto__` key; a duplicate key; in YAML also a tag, a key that is
no string, a second document and the line breaks U+0085, U+2028 and U+2029. A plain `off` is the severity; `no` and
`on` are words to both and are no severity. A file name with a brace is refused.
A number or a date that is not a plain decimal (`010`, `1_000`, `0x1F`, `2024-01-01`, `1e999`), and a whole
number past 2^53 (in YAML, 2^53 or more), is refused too: quote it, or write it in decimal.
There are still two parsers: these refusals close the differences read in them, and do not prove there is no other.

The ruleset may extend `spectral:oas` (recommended, `all` or `off`), set its
rules and declare rules of its own with the core functions. A ruleset in JavaScript, another `extends`, `functions`,
`overrides` and a `then` that calls any other function are refused: the run places no other file of the project's, and JavaScript cannot be read without running it. With no
ruleset, the plan places one that extends `spectral:oas`, so the run always names its ruleset.

Keys of the ruleset: `extends`, `rules`, `aliases`, `description`, `documentationUrl` and `parserOptions` are served.
Any other key at the top is refused by name.

A rule's entry has to say what the run does, so these are refused too:

- any key but `severity` in a definition over a rule of `spectral:oas`, where the ruleset extends it;
- a declared rule that takes the name of a rule of `spectral:oas`, where the ruleset does not extend it;
- `formats: []` on a declared rule, which would read no document;
- a `parserOptions` severity other than `error`;
- `formats` at the top of the ruleset (a declared rule may name its own).

Spectral can load code from a ruleset, so the manifest sets `config_loads_code` and names in `code_configs` every
ruleset file Spectral looks for.

`build` writes `spectral.yaml`, which gragas places at `.gragas/presets/spectral/spectral.yaml` and a run names with
`--ruleset`. It extends `spectral:oas` with every rule off and sets the severity of each rule the root's entries bind, so
no rule runs that the rulebook does not bind. A rule of the rulebook's own is bound under its own key, with its
definition (`given`, `then` and the rest, without `severity`) as the value; its functions are core ones too. A rule set
to warning is written at `warn`, one left out or set to report is not on, and what only some folders ask is named as not
done. Two entries of one key in a folder are refused.

The entry of a declared rule may hold `options`, which `build` writes as the `functionOptions` of its definition's one
`then`, so that a project says a choice of its own, such as the casing of a kind of name, and the rulebook holds the
rest. For `casing`, `type` is one of `flat`, `camel`, `pascal`, `kebab`, `cobol`, `snake` and `macro`. Refused, with the
entry's name: options on a rule of `spectral:oas` or on one Spectral reports itself, on a definition whose `then` is a
list or holds `functionOptions` already, options that are no mapping, and another casing. Spectral itself judges the
options of the other functions. A folder whose options differ from the root's is named as not done.

A built ruleset that writes an entry's options names those rules on the line below the mark, so that `entries` gives
the options back apart from the definition. The options are read from the definition itself; `functionOptions` that a
definition holds of its own stay in it. A name there that is no declared rule with `functionOptions` is refused.

A rule on trial is written at `warn`. A folder that has a rule on trial where the root enforces it, or the other way
round, is named as not done.

`compare` holds each rule the project's own ruleset at the root sets against the entry of its name: at a lower severity
it is weaker, at a higher one stricter, and a rule no entry names is extra. A ruleset in JavaScript, one the plugin does
not read and a definition that differs from the entry's are listed as not compared.

Entries are keyed by rule name, as a finding's `code` carries it, plus `parser`, `invalid-ref` and
`unrecognized-format`, which Spectral reports itself: they are no rule, and a ruleset served here cannot lower them.
`unrecognized-format` is on only when the ruleset holds a format: one that extends `spectral:oas`, or names `formats`
on a declared rule. A
`hint` is an `info`. While its rule is on, the entry of a declared rule carries its definition as the value, and `build` writes it back.
The value does not hold what an alias points to, so `build` refuses a `given` that begins with `#`. It also refuses a
definition that holds `severity` or `recommended`, which the entry itself says. A fixture whose
name Spectral would read as a pattern is refused. A run fails when Spectral cannot find one of the documents it was
given, rather than lint the others and pass. Every file of a document has to be a fixture: a result in a file that a
`$ref` reaches and that is none makes the run one that did not run.

A file in which Spectral knows no format, an empty one among them, is "did not run" under the built ruleset. Under a
project's own ruleset it is too, unless a rule that names no format is on: that rule did read the file. A file without
the part a rule looks at is clean.

`report` counts the results of the project's own run by rule and file. Make it at the repository's root, since the
report names files from the folder it was started in:

```sh
spectral lint --format json --fail-on-unmatched-globs <documents> > spectral.json
```

Without `--fail-on-unmatched-globs` a pattern that matches no document is not refused. A report that is empty, cut off or
of another form is an error, never a count of none. A report without findings cannot show which files were read.

The release brings `@scarf/scarf` 1.4.0, whose install script reports the install to its maker when the package is
installed without `--ignore-scripts`.

## Setting Spectral up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install Spectral in a folder of its own outside every project, with the other two packages
at the versions above. `--ignore-scripts` keeps the install script above from running:

```sh
npm install --prefix /home/me/tools/spectral --save-exact --ignore-scripts \
  @stoplight/spectral-cli@6.17.1 @stoplight/spectral-rulesets@1.23.1 @stoplight/spectral-core@1.24.1
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "sandbox": "netblock",
  "tool-paths": {
    "/home/me/src/shop": {
      "spectral@6.17.1": "/home/me/tools/spectral/node_modules/.bin/spectral"
    }
  }
}
```

To name it for every project, write the `spectral@6.17.1` line in the tools file instead.
Keep `sandbox: netblock` in the settings file: gragas runs Spectral only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.

## A project's own lines

`.gragas/presets/spectral/project.yaml` is a ruleset laid over the built one, and is held to what a ruleset of the
project's is held to. Its value wins over the rulebook's key by key, rule by rule, and a list it writes is its own whole.
A key left empty is no line. A severity alone over a rule the rulebook defines changes that rule's severity. `gragas check` names a rule it lowers or
switches off, and a definition it changes in what it matches, as weaker.
