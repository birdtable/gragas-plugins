# syncpack

The syncpack plugin, for syncpack 15.3.3 up to 16. syncpack cannot extend a config, so the plugin places
`syncpackrc.json` and the setting is `syncpack lint --config <the placed file>`. The project's own `project.json` is
merged into the preset (objects key by key, the project winning, a list the project writes its own whole), and is held
to the same allowlist as a config.

An entry is one of syncpack's status codes of an instance that is not valid. Each is on, at syncpack's own severity:
the seven codes of a misconfiguration (`RefuseToPinLocal` and its kind) are `warning`, unless `strict` or a version
group ranks them `error`, and every other code is `error`. The preset is `{}`, and the preset op refuses an entry that
is off or at another severity.

The config is read as JSON, from `.syncpackrc`, `.syncpackrc.json` or `syncpackrc.json`, and by an allowlist. A key or
value the plugin does not know to leave the checks as they are is refused by name: among them `packages`,
`dependencyTypes` and `specifierTypes` in a version group (each splits the instances of a dependency between groups, and
a group compares only its own), a suspect code raised to `error` by a group that does not claim every instance,
`isIgnored`, a severity of
`warn`, the `sameRange`, `sameMinor` and `semverRangeOnly` policies, `dependencyGroups`, a `source` pattern that leaves
the project or starts with `!`, and any key a later syncpack adds. The keys that only `syncpack format` or
`syncpack update` read are taken, since a run is neither. `source` and `sourceMode` are taken as the project's layout.
A config in code or YAML is refused. The manifest declares `config_loads_code`, so every read of a config is sandboxed.

A run is `syncpack json`, one JSON object a line, and asks no registry. Exit 0, and exit 1 with a report, are runs; exit
1 with none is a run that did not happen. A finding names its `package.json`; the report gives no line.
