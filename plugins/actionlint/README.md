# actionlint

The actionlint plugin of plugin contract 3, for actionlint 1.7.12. One entry for each of the 18 kinds that release
reports. The run turns shellcheck and pyflakes off, so those two entries are off.

An entry's value lists the config's ignore patterns. `runner-label` also shows the config's self-hosted runner labels,
and `expression` its `config-variables`, since each changes what that kind reports.

The run reads actionlint's one-line output. A line that is no problem of a file the run was given, as a message over
two lines would be, is a run that did not happen, never one line skipped.
