# syncpack

The syncpack plugin, for syncpack 15.3.3 up to 16. syncpack cannot extend a config, so the plugin places
`syncpackrc.json` and the setting is `syncpack lint --config <the placed file>`. The project's own `project.json` is
merged into the preset (objects key by key, the project winning, a list the project writes its own whole).

An entry is one of syncpack's status codes of an instance that is not valid. syncpack has no switch for one code, and
ranks a code only inside a version group, so every entry is on at `error`, the preset is `{}`, and the preset op refuses
an entry that is off or at another severity. A project's version groups can rank a code `warn`, and its finding is then
a warning.

The config is read as JSON, from `.syncpackrc`, `.syncpackrc.json` or `syncpackrc.json`. A config in code or YAML is refused, and so is a
`source` pattern that leaves the project. The manifest declares `config_loads_code`, so every read of a config is
sandboxed.

A run is `syncpack json`, one JSON object a line. Exit 0, and exit 1 with a report, are runs; exit 1 with none is a run
that did not happen. A finding names its `package.json`; the report gives no line.
