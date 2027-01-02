# Changelog of the stylelint plugin

## 4.2.0

Since 4.1.0.

The plugin serves Stylelint from 17.16.0. Below 18.0.0, which lacks `at-charset-rule-no-invalid`,
`declaration-property-custom-property-allowed-list`, `value-no-invalid` and
`value-type-custom-property-required-list`, `build` leaves out an entry of one of them and names its rules under
`not_done`: nothing holds them there. It does the same from 18.0.0 on for
`declaration-block-single-line-max-declarations`, which 18 dropped.

`report` counts the warnings of a project's own run, written with `--formatter json`, by rule and file. A report
in which Stylelint refused an option is refused, not counted.

`compare` says which way a list option named `ignore…` differs, by set: a list that holds fewer of the same names is
stricter, one that holds more is looser. Other names, or a `/regex/` that differs, give no direction.

## 4.1.0

Since 4.0.1.

Where two sets of files have one key with different settings, `build` names the rules of the earlier set under
`not_done`: the later set's override holds in the files of both.

`compare` gives a line whose value alone differs from the entry's as the two values, so a project can keep its
own. An override whose patterns name whole folders is said by the line's folders, from the project's root, with no
line number, so that gragas records it for each folder.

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

Where an entry has options and no value, an object the project changed takes the options' place. A number or a
string cannot, since the secondary options are an object, and the rule is named under `not_done` as `change-folder`.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
- A changed value that `build` cannot give is named under `not_done` as `change-folder`, so `check`
  says that the rule is not checked at that value.
- With no rule on, `build` answers the shown file, `stylelint.shown.json`, alone.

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
