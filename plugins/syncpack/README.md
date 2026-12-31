# syncpack

The syncpack plugin, for syncpack 15.3.3 up to 16. syncpack cannot extend a config, so gragas builds
`.gragas/presets/syncpack/syncpackrc.json` and the setting is `syncpack lint --config <that file>`. The project's own
lines stand in `project.json` beside it: they go into the built file (objects key by key, the project winning, a list
the project writes its own whole) and are held to the same allowlist as a config, so a line that weakens a check
builds nothing. `gragas check` names such a line in either file. It shows the project's `source`, which says which
`package.json` files syncpack reads, and does not judge it. A config syncpack would take by itself (`.syncpackrc`,
`.syncpackrc.json`) is named by check, to be moved into `project.json`. One run of syncpack reads the whole workspace,
so there is one built file: what a rulebook or a decision asks of one folder alone, or asks to be off or lower, is
listed as not done.

The `syncpack` package is a launcher: the binary comes from one of eight optional packages, `syncpack-linux-x64`,
`syncpack-linux-x64-musl`, `syncpack-linux-arm64`, `syncpack-linux-arm64-musl`, `syncpack-darwin-x64`,
`syncpack-darwin-arm64`, `syncpack-windows-x64` and `syncpack-windows-arm64`. Where the one for the system is not
installed, a run did not happen.

An entry is one of syncpack's status codes of an instance that is not valid. Each is on, at syncpack's own severity:
the seven codes of a misconfiguration (`RefuseToPinLocal` and its kind) are `warning`, unless `strict` or a version
group ranks them `error`, and every other code is `error`. `DiffersToNpmRegistry` is no entry, since only
`syncpack update` reports it. The built file is `{}`, or sets `strict` where an entry asks a suspect code at `error`.

A rule on trial is asked at `warning`: a suspect code is not set `strict` for it, and a code that syncpack fails a run
on is named under `not_done`.

The config is read as JSON, from `.syncpackrc`, `.syncpackrc.json` or `syncpackrc.json`, and by an allowlist. A key or
value the plugin does not know to leave the checks as they are is refused by name: among them `packages`,
`dependencyTypes` and `specifierTypes` in a version group (each splits the instances of a dependency between groups, and
a group compares only its own), `snapTo` (it compares nothing where no snap target holds the dependency), a suspect code
raised to `error` by a group that does not claim every instance, `isIgnored`, `isDisabled` in a semver group, a severity
of `warn`, the `sameRange`, `sameMinor` and `semverRangeOnly` policies, `dependencyGroups`, a `source` pattern that
leaves the project or starts with `!`, and any key a later syncpack adds. The keys that only `syncpack format` or
`syncpack update` read are taken, since a run is neither. `source` and `sourceMode` are taken as the project's layout.
A config in code or YAML is refused. The manifest declares `config_loads_code`, so every read of a config is sandboxed.

A run is `syncpack json`, one JSON object a line for each instance, valid ones too, and asks no registry. Exit 0, and
exit 1 with a report that ends in syncpack saying it found issues, are runs; anything else is a run that did not
happen. A finding names its `package.json`; the report gives no line. syncpack leaves out a file that `source` does not
name or that an ignore file above the run covers, and says nothing of it. So a run must report something of each file
it was given, and a config read something of the root `package.json`: a `source` that leaves the root out is not read,
so add `"package.json"` to `source`.

## Setting syncpack up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install syncpack in a folder of its own outside every project, at a version in the plugin's
range (`>=15.3.3 <16.0.0`):

```sh
npm install --prefix /home/me/tools/syncpack syncpack@15.5.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "syncpack@15.5.0": "/home/me/tools/syncpack/node_modules/.bin/syncpack"
    }
  }
}
```

To name it for every project, write the `syncpack@15.5.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
