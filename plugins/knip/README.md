# knip

The knip plugin, for knip 6.44.1 up to 7. knip cannot extend a config, so the plugin places `knip.json` and the setting
is `knip --config <the placed file>`. The preset is strict JSON with no mark comment, and the project's own
`project.json` is merged into it (objects key by key, the project winning, a list the project writes its own whole). A
note names each rule of the preset the project's file weakens, excludes or leaves out of its `include` list. A preset
that would turn on a type knip cannot then report is refused: `devDependencies` or `optionalPeerDependencies` while
`dependencies` is off, and `subpaths` before 6.45.0.

An entry is one of knip's issue types, ranked `error` or `warn` by knip's `rules`. `nsExports`, `nsTypes` and `cycles`
are off unless `include` names them. `subpaths` is in 6.45.0 and later.

The config is read as JSON, from `knip.json` or `.knip.json`. A config in code is refused, and so is one that reaches
beyond its one file: `preprocessor`, `reporter`, `tsConfig`, or an `entry`, `project` or `paths` pattern outside the
project. knip loads the config files of the tools a package uses, which are code, so the manifest declares
`config_loads_code` and every run is isolated.

A run is `knip --reporter json`. Exit 0 and 1 carry the report; anything else is a run that did not happen. An issue at
a file that is neither a fixture nor one the plan placed also makes the run one that did not happen.
