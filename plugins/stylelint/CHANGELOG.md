# Changelog of the stylelint plugin

## 4.1.0

Since 4.0.1.

The manifest names the config files `check` compares, and those that stop the comparison.

A rule bound to some files, where the config takes the built file and the probe is not one of them, is `unseen`, not
`missing`.

`compare` answers each entry of the plan against what Stylelint printed of the project's own config. A known
difference is a line, so a rule that an override switches off or sets otherwise reads weaker. Beside a config with
`ignoreFiles`, or one that takes from a package or a file beside it other than the built one, no rule reads "covered".
The manifest says `compare` and needs `built-results`, without which gragas neither calls it nor sends it a print, and
the plan prints the built files. What `compare` cannot see
whole is an `unseen` row, and a weaker line carries the project's whole value, an
override's with its `files`.

`build` no longer names a rule under `not_done` for a folder where the config above switches it off.

## 4.0.1

Since 4.0.0. `entries`, and the config read `plan` makes for it, take the built file of a package below the root at the
path `build` writes it, such as `apps/web/stylelint.config.mjs`. A run still takes a config of the project root alone.

`entries` reads a built file that has `overrides`, at the root and below it: a rule of some files, a folder's and an
exempt file's come back as exceptions of their entries, with files read from the config's folder. What gragas cannot
read there is said as partial. The plugin needs the engine feature `entry-except`, and every entry says its exceptions,
none as an empty list.

## 4.0.0

Since 3.0.1. Plugin contract 4: `build` takes the place of `preset`. It writes `stylelint.config.mjs` for each package
under `.gragas/presets/stylelint/` and asks for one `extends` line in the package's own config. A rule that holds in
some files, a folder that leaves a rule out and a rule at report are overrides of that file. What cannot be said is
named under `not_done`. A key that another set of files holds is not switched off. An override of some files holds the parts of every file of a shared setting too. A part of a
shared setting that is on trial beside an enforced one is left out, and is named there too.

`plan` reads the root's built file for a config that names it, so `entries` can print such a config. A findings run
is not given the file, and refuses such a config by name. `compare` is not provided.

A findings run whose config is the built file runs Stylelint with that file, so a rule that holds in some files runs
there.
