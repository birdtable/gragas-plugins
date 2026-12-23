# spectral

The Spectral plugin lints OpenAPI documents, for the `api-spec` target. It takes `@stoplight/spectral-cli` 6.17: the
rules of `spectral:oas` its entries list (`rules.go`) are read from the ruleset package that release is locked with,
since Spectral prints no list of them.

It reads one ruleset, in YAML or JSON.
Spectral reads a ruleset with its own parsers and drops their errors, so one they could read otherwise is refused: a
`.json` file that is not strict JSON; a `<<` key, quoted or not; a duplicate key; in YAML also a tag, a key that is
no string, a second document and the line breaks U+0085, U+2028 and U+2029. A plain `off` is the severity; `no` and
`on` are words to both and are no severity. A file name with a brace is refused.
A number or a date that is not a plain decimal (`010`, `1_000`, `0x1F`, `2024-01-01`, `1e999`), and a whole
number past 2^53 (in YAML, 2^53 or more), is refused too: quote it, or write it in decimal.
There are still two parsers: these refusals close the differences read in them, and do not prove there is no other.

The ruleset may extend `spectral:oas` (recommended, `all` or `off`), set its
rules and declare rules of its own with the core functions. A ruleset in JavaScript, another `extends`, `functions`,
`overrides` and a `then` that calls any other function are refused: the run places no other file, and JavaScript cannot be read without running it. With no
ruleset, the plan places one that extends `spectral:oas`, so the run always names its ruleset.

Keys of the ruleset: `extends`, `rules`, `aliases`, `description`, `documentationUrl` and `parserOptions` are served.
Any other key at the top is refused by name.

A rule's entry has to say what the run does, so three more things are refused:

- any key but `severity` in a definition over a rule of `spectral:oas`;
- a `parserOptions` severity other than `error`;
- `formats` at the top of the ruleset (a declared rule may name its own).

Spectral can load code from a ruleset, so the manifest sets `config_loads_code` and names in `code_configs` every
ruleset file Spectral looks for.

The preset extends `spectral:oas` with every rule off and sets the severity of each rule it binds, so no rule runs that
the rulebook does not bind. A rule of the rulebook's own is bound under its own key, with its definition (`given`,
`then` and the rest, without `severity`) as the value; its functions are core ones too.

Entries are keyed by rule name, as a finding's `code` carries it, plus `parser`, `invalid-ref` and
`unrecognized-format`, which Spectral reports itself: they are no rule, and a ruleset served here cannot lower them.
`unrecognized-format` is on only when the ruleset holds a format: one that extends `spectral:oas`, or names `formats`
on a declared rule. A
`hint` is an `info`. The entry of a declared rule carries its definition as the value, and the preset writes it back.
The value does not hold what an alias points to, so the preset refuses a `given` that begins with `#`. It also refuses a
definition that holds `severity` or `recommended`, which the entry itself says. A fixture whose
name Spectral would read as a pattern is refused. A run fails when Spectral cannot find one of the documents it was
given, rather than lint the others and pass. An empty file, or one without the part a rule looks at, is clean:
Spectral reads it and the rule has nothing to match.

The release brings `@scarf/scarf` 1.4.0, whose install script reports the install to its maker when the package is
installed without `--ignore-scripts`.
