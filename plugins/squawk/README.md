# squawk

The Squawk plugin lints SQL migrations, for the `migration` target. It takes Squawk 2.75.0 alone: the rules its entries
list (`rules.go`) are read from that release's source, since Squawk prints no list of them.

Its config is one TOML file, read for `included_rules` and `excluded_rules`. Any other key is refused by name, since
one such as `pg_version` or `assume_in_transaction` may change what a rule reports, and `excluded_paths` is refused
because Squawk would skip a file they match without saying so. A config whose name holds a brace is refused. Squawk runs no config file as code, so
`code_configs` is empty. With no config, the plan places an empty one, so the run always names its config.

Entries are keyed by rule name, as a finding carries it, plus `syntax-error` for a file that does not parse and `unused-ignore`,
which Squawk prints and no config can name: both are always on, so no built file can switch them off.
`require-timeout-settings` is no entry: a config may name it, and it stands for `require-lock-timeout` and
`require-statement-timeout`, which are the names a finding carries. A build from an entry that names it is refused: name those two. Every finding is an error, since one violation
fails Squawk's exit status. The built `squawk.toml` excludes every default rule no entry turns on, so no other rule runs. A run lints up to 16 fixtures and collects them: one that is not there after it was not linted, so the
check did not run. More than 256 fixtures are refused. A fixture whose name Squawk would read as a pattern is refused, and so is one named as the empty file the config is
tried over, `gragas-squawk-probe.sql`.

A bare `-- squawk-ignore` or `-- squawk-ignore-file`, with no rule name, ignores every rule, and gragas does not see it.
The waiver comment cannot work for `syntax-error` or `unused-ignore`, which no comment can name.

Squawk has one config for a whole run and no warning level: a rule is on in every folder or in none, and every
violation fails the run. What an entry or the project asks beyond that is named as not done. `gragas explain` and
`gragas check` read the project's own config for the keys a rule of the rule book binds.

A rule on trial fails a run like any other, and is named as not done.

## Setting Squawk up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install Squawk in a folder of its own outside every project, at a version in the plugin's
range (`>=2.75.0 <2.76.0`):

```sh
npm install --prefix /home/me/tools/squawk squawk-cli@2.75.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "squawk@2.75.0": "/home/me/tools/squawk/node_modules/.bin/squawk"
    }
  }
}
```

To name it for every project, write the `squawk@2.75.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.

## A project's own lines

`.gragas/presets/squawk/project.toml` holds `included_rules` and `excluded_rules`, and no other key: it is held to what
a config is held to. A list it writes is the whole list of the built file, in place of the rulebook's. So an
`included_rules` that lacks a rule the rulebook asks for turns that rule off, and an `excluded_rules` drops the rulebook's
exclusions, so Squawk's other default rules are reported again. A rule it includes is not left excluded by the
rulebook's list. `gragas check` names what its lines weaken.
