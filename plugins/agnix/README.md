# agnix

The agnix plugin, on plugin contract 4. It serves the `prose` target. A rule's key is its id, the `rule` of each
entry of agnix's `diagnostics`.

## The rules and their levels

agnix prints no list of the rules it runs, so `rules.txt` holds those of 0.62.0, and the plugin serves that release
only. A rule's default level is the highest the release's source can emit it at, which for some rules depends on the
file or the engine checked. A project's `rules.severity` replaces it. Info is reported as a warning.

agnix runs AGM-008, AGM-009, AS-025, VER-001, XP-004, XP-005 and XP-006 only when it walks a folder. The plugin names
the files it checks, so these rules read off and the build refuses to turn one on.

## What it reads of a config

`.agnix.toml` or `shared.agnix.toml`: in `[rules]` the category keys, `disabled_rules` and `severity`; outside it
`ignore_inline_suppressions`, `locale` and `severity`, which cannot make the check pass a file. Everything else is
refused, because it takes files or rules out of the check, changes what the rules expect, or is a key the plugin does
not know.

agnix skips a file it does not know by its name. A run that checked another number of files than it was given did not run. A run
of a project with no config places an empty one and names it, so that agnix finds no other.

A side of an example pair may be a folder. The `package.json` of the folder of a `CLAUDE.md` or `CLAUDE.local.md` (for
one in `.claude`, of the folder above) is not named to agnix and not counted: CC-MEM-004 reads it and checks nothing in
it. agnix's report does not say what it read, so a `package.json` that is missing, unreadable or not read gives no
finding.

## The config it builds

`shared.agnix.toml` turns off each rule with no entry and each rule whose entry is off, and sets a level for each of
the others. agnix has every rule on by default. A rule of the rulebook that is left out, or set to report, is left out;
a rule set to warn, and an entry on trial, is written `Warning`.

A project's own lines stand in `.gragas/presets/agnix/project.toml`, under the same keys as a config (below). They
stand over the built ones: `disabled_rules`, a category that is `false` and a `severity` replace what the entries ask,
and the compare says each one that is weaker. Of the other keys, `ignore_inline_suppressions` and `locale` are written;
the rest that a config may hold are accepted and not written. A file with any other key is refused. agnix has one level a rule and the
project one config, so what is decided of one folder alone is listed as not done. No rule takes a value or exempts
files. Two entries of one rule that differ in one folder are refused. A `severity` in the project's file for a rule that
no entry turns on is not written.

The project's `.agnix.toml` is not read by the run, which names the built config. gragas's check reports the file and
says where its lines belong.

## Build

From the root of the repository:

```sh
task wasm -- plugins/agnix "$PWD/plugins/agnix/5.0.2/plugin.wasm"
```

Then write the file's SHA-256 into `5.0.2/plugin.json`.
