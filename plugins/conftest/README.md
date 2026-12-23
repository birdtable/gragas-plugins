# conftest

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. A run that gives no result for a file it
named (with `combine`, no `Combined` result), or that exits 1 and raises nothing, did not run. Its keys are read in lower case, as
Conftest reads them. A policy path that holds `*`, `?`, a bracket, a brace or a colon is refused: the plan reads
its files by a glob, which takes these as signs where Conftest does not. A
policy path or a namespace that holds a comma, a quote or a line break is refused too: Conftest splits a value there.
A policy folder with exceptions is not read: Conftest takes a rule's failures out where an
`exception` rule names it, so the rule may never fire. The plugin refuses the word `exception` in the code of a file of
a namespace it reads (a comment or a string that holds it is read). In a file of a package above such a namespace it
refuses the next part of that namespace's name outside every bracket with no dot before it: a rule that reaches into
the package below stands there, however it is written. It also refuses a package named `exception` below such a
namespace, a package line it cannot read, a string that does not end and a template string.
This is a limit of reading a policy without Rego's parser, not a promise that every other way to switch a rule off is
found.
The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).

Keys of `conftest.toml`: `policy`, `namespace`, `all-namespaces` and `combine` are served. The run passes `--policy`,
and `--namespace` or `--all-namespaces`, with what the plugin read. With `combine` the run wants one result, `Combined`.
These are read past: `output` and `no-color` (the run's own `--output json` and `--no-color` win), `no-fail` (it changes
the exit code only: the findings are read from the output), `quiet` (a run that prints no results did not run),
`suppress-exceptions`, `junit-hide-message`, `github-hide-passed`, `trace`, `strict`, `rego-version`,
`show-builtin-errors`, `tls` and `stdin-filename`. Every other key is refused by its name. Of those, `update`, `data`,
`capabilities`, `proto-file-dirs`, `parser`, `ignore` and `fail-on-warn` pass at their default: empty, or `false`.
A namespace that holds `*`, `?`, `[` or a backslash is refused: name each namespace in full, or set `all-namespaces`.

A run is refused over a policy with exceptions, as the entries are, and an answer that holds exceptions did not run.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's Rego policies with its
rules yet: when a rule binds conftest, it prints
`conftest: no reader is held for this tool, so its rules were not checked`.

- `gragas plugin record` records a run of the tool.
- The plugin has no preset. `gragas preset` refuses a rulebook whose rules bind conftest, since nothing writes one,
  unless the rulebook lists the tool under `hand_written_presets`, which it may only while no installed plugin serves
  the tool. `gragas prove` never starts the plugin.
