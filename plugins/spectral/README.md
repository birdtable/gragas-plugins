# spectral

The Spectral plugin lints OpenAPI documents, for the `source` target. It takes `@stoplight/spectral-cli` 6.17: the
rules of `spectral:oas` its entries list (`rules.go`) are read from the ruleset package that release is locked with,
since Spectral prints no list of them.

It reads one ruleset, in YAML or JSON. The ruleset may extend `spectral:oas` (recommended, `all` or `off`), set its
rules and declare rules of its own with the core functions. A ruleset in JavaScript, another `extends`, `functions`
and `overrides` are refused: the run places no other file, and JavaScript cannot be read without running it. With no
ruleset, the plan places one that extends `spectral:oas`, so the run always names its ruleset.

A rule's entry has to say what the run does, so three more things are refused:

- any key but `severity` in a definition over a rule of `spectral:oas`;
- a `parserOptions` severity other than `error`;
- `formats` at the top of the ruleset (a declared rule may name its own).

Spectral can load code from a ruleset, so the manifest sets `config_loads_code` and names in `code_configs` every
ruleset file Spectral looks for.

The preset extends `spectral:oas` with every rule off and sets the severity of each rule it binds, so no rule runs that
the rulebook does not bind.

Entries are keyed by rule name, as a finding's `code` carries it, plus `parser`, `invalid-ref` and
`unrecognized-format`, which Spectral reports itself: they are no rule, and a ruleset served here cannot lower them. A
`hint` is an `info`. The entry of a declared rule carries its definition as the value, and the preset writes it back.
The value does not hold what an alias points to, so the preset refuses a `given` that begins with `#`. A fixture whose
name Spectral would read as a pattern is refused.

The release brings `@scarf/scarf` 1.4.0, whose install script reports the install to its maker when the package is
installed without `--ignore-scripts`.
