# conftest

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. Its keys are read in lower case, as
Conftest reads them. A policy path that holds `*`, `?`, a bracket, a brace or a colon is refused: the plan reads
its files by a glob, which takes these as signs where Conftest does not. A
policy path or a namespace that holds a comma, a quote or a line break is refused too: Conftest splits a value there.
The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's Rego policies with its
rules yet: when a rule binds conftest, it prints
`conftest: no reader is held for this tool, so its rules were not checked`.

- `gragas plugin record` records a run of the tool.
- The plugin has no preset. `gragas preset` refuses a rulebook whose rules bind conftest, since nothing writes one,
  unless the rulebook lists the tool under `hand_written_presets`, which it may only while no installed plugin serves
  the tool. `gragas prove` never starts the plugin.
