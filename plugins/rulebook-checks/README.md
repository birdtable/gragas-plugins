# rulebook-checks

The plugin for the checkers of the `rulebook-checks` package, 7.0.0 up to 9. gragas starts none of them: CI does, with
the run line `gragas init` prints. The plugin builds `.gragas/presets/rulebook-checks/checks.json` from the rulebook's
bindings and reads its entries back, so `gragas check` sees a check that was taken out or lowered.

An entry is `<check>/<part>`. In the file it holds `rules`, the rules it is checked for, `level` (`error`, `warning` or
`info`), `files`, the globs it reads (none is every file), `exempt`, the globs it does not read, and the check's own
options beside them.

The checkers take one config for the repository, so the entries of every folder go into one file at its root. A folder's
entry is held to the folder by its globs. Where the file cannot say a thing, it checks more, never less, and the build
lists it as not done: a level or a rule left out for some rules of a check only, an exempt glob that would hide a file
another folder has checked, and a project's own value for a rule, which no check has a setting for. Two folders that
give one check different options build nothing.

With every check off, no `checks.json` is built.

The config is read by the runner's form: one member `checks`, and in each entry the four members above. A file of
another form is named and not read. The globs themselves are the runner's to judge.

A project has no lines of its own here: with `.gragas/presets/rulebook-checks/project.json` there, the build is refused.
Where a project keeps what a check reads is a place: the release declares it and `.gragas/pin.json` names it. What a
project leaves out is a line of `skip` there, with its folders and its reason. `level`, `files` and `exempt` are the
rulebook's, so that no line gets past what the runner asks of a skip.
