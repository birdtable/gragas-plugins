# Changelog of the stylelint plugin

## 4.0.1

Since 4.0.0. `entries`, and the config read `plan` makes for it, take the built file of a package below the root at the
path `build` writes it, such as `apps/web/stylelint.config.mjs`. 4.0.0 refused it, so the built files of a book with
packages could not be read back. A run still takes a config of the project root alone.

`entries` reads a built file that has `overrides`, at the root and below it: a rule of some files, a folder's and an
exempt file's come back as exceptions of their entries, with files
read from the config's folder. What gragas cannot read there is said as partial. 4.0.0 refused such a file. The plugin now needs the engine
feature `entry-except`, and every entry says its exceptions, none as an empty list.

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
