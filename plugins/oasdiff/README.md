# oasdiff

The oasdiff plugin reports the breaking changes between two OpenAPI descriptions, for the `api-spec` target. It takes
oasdiff 1.45.0 alone: the rules its entries list (`rules.go`) are that release's. A new release of oasdiff is a new
release of this plugin.

oasdiff compares two documents and a run takes one example file, so the file holds both: the base, a `---` line, then
the revision. This form is for example pairs only. A project's own gate run gives oasdiff its base from git and isn't
this plugin's work.

The `---` is at column 0, alone or followed by a comment; one on the first line opens the base and splits nothing. A
file that does not hold two documents is refused. A side with no `openapi` key, or no path with an operation, was not compared, so the run
did not run. A `$ref` to another file or a URL is never followed (`--allow-external-refs=false`), so such a document
makes a run that did not run.

A finding is keyed by oasdiff's rule id and names the example file. Where oasdiff places the change in the revision,
its line is the line of the example file; a change it places only in the base, such as a removal, has no line. A run
passes `--stability-level draft`, so it compares the operations of every `x-stability-level`, `draft` and `alpha`
included.

The config is a severity levels file (`.txt`): a rule id and `err`, `warn`, `info` or `none` on each line. An
`.oasdiff` or `oasdiff` config file is served only when it sets nothing: each of its keys can hide findings or decide
what fails, or names a file that does, so it is refused by name. The run always names its own empty config, so oasdiff
looks none up. oasdiff runs no config file as code, so `code_configs` is empty.

Of the environment, oasdiff 1.45.0 reads `OASDIFF_CONFIG`, a config file's path, which the run's `--config` wins over,
and variables that serve `--open`, which a run never passes.

The plugin knows the rules of 1.45.0 and does not ask the binary.

The plugin builds one severity levels file from the entries of every folder, and gives `none` to every error and
warning rule that nothing asks for, so no other rule runs, unless `default-levels` (below) is on. It holds no mark, because oasdiff reads no comment in it. A
rule is on in every folder or in none: what a folder asks otherwise is named as not done. A trial rule, and a rule
whose every asking is given a warning, is written as a warning. What is at report, or waits for a person, is written to
`shown.json`.

`gragas check` names each config at the project's root that oasdiff takes by itself, and an oasdiff config that sets
anything is named as not read. A severity levels file of the project's own, other than its `project.txt`, is not compared with the rule book.

`testdata/record.json` plans the recordings of oasdiff 1.45.0, which the record job writes on a hosted runner.

## The entry `default-levels`

One entry is no rule of oasdiff's: `default-levels` keeps the levels oasdiff gives its checks by itself. With it on, an
error or warning rule that no entry names is written at its default, not at `none`, and a rule that an entry names has
that entry's level, `none` where it is left out, at report or switched off. An info rule is written at `info`, which is
its default; by those lines the file shows that the entry is on, so `entries` of it lists `default-levels`, and a finding
of an error or warning rule at its default is reported under `default-levels` too. A rule one folder switches off is off
for every folder, and the others that have the entry are told. Bound at warning, or given a warning, the entry writes each default error as a warning. Left out, at report or
switched off, the entry changes nothing. The defaults are `rules.go`'s, held to what the pinned oasdiff prints of
itself.

`gragas check` then holds a project's line for a rule no entry names to its default: a lower level is weaker. The line
and each value name the rule. A rule that is left out or at report is not told apart from one no entry names there, so a
project's `none` line for it is called weaker.

## A project's own lines

`.gragas/presets/oasdiff/project.txt` is a severity levels file: a check id and a level on each line. Its level wins over
the rulebook's, check by check. `gragas check` names each line that reports less than the rulebook asks.
