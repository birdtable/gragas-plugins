# squawk

The Squawk plugin lints SQL migrations, for the `migration` target. It takes Squawk 2.75.0 alone: the rules its entries
list (`rules.go`) are read from that release's source, since Squawk prints no list of them.

Its config is one TOML file, read for `included_rules` and `excluded_rules`. Any other key is refused by name, since
one such as `pg_version` or `assume_in_transaction` may change what a rule reports, and `excluded_paths` is refused
because Squawk would skip a file they match without saying so. A config whose name holds a brace is refused. Squawk runs no config file as code, so
`code_configs` is empty. With no config, the plan places an empty one, so the run always names its config.

Entries are keyed by rule name, as a finding carries it, plus `syntax-error` for a file that does not parse and `unused-ignore`,
which Squawk prints and no config can name: both are always on, so a preset cannot switch them off.
`require-timeout-settings` is no entry: a config may name it, and it stands for `require-lock-timeout` and
`require-statement-timeout`, which are the names a finding carries. A preset that names it is refused: name those two. Every finding is an error, since one violation
fails Squawk's exit status. The preset excludes every default rule the rulebook does not bind, so no other rule runs. A run lints up to 16 fixtures and collects them: one that is not there after it was not linted, so the
check did not run. More than 256 fixtures are refused. A fixture whose name Squawk would read as a pattern is refused, and so is one named as the empty file the config is
tried over, `gragas-squawk-probe.sql`.

A bare `-- squawk-ignore` or `-- squawk-ignore-file`, with no rule name, ignores every rule, and gragas does not see it.
The waiver comment cannot work for `syntax-error` or `unused-ignore`, which no comment can name.
