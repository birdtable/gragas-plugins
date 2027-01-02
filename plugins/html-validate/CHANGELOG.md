# Changelog of the html-validate plugin

## 4.0.1

Since 4.0.0.

- `compare` gives a line whose options alone differ from the entry's as the two option objects, as the rules take no
  value, so a project can keep its own.
- `build` writes a changed value that is an options object as the rule's options, so the number a project keeps is the
  one its built file holds.
- `build` names a change it could not make as `change` or `change-folder`, which gragas reads, so `check` says the rule
  is not checked at the pin's value.
- The manifest names the config files `check` compares, and the flat configs that stop the comparison.
- Built on gragas-plugin-sdk at commit 3b464163.
- `compare` answers each entry of the plan against what html-validate printed of the project's own config. A setting
  whose direction is not known is a weaker line. Beside a rule that the one file printed does not show, no rule reads
  "covered".
- The manifest says `compare` and needs `built-results`, without which gragas neither calls it nor sends it a print,
  and the plan prints the built files.
- What `compare` cannot see whole is an `unseen` row, and a weaker line carries the project's whole value. A flat
  config's rc files and a config below the project's root are `unseen` rows.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
- With no entry to write, `build` answers the shown file, `htmlvalidate.shown.json`, alone.

## 4.0.0

Since 3.0.2. Plugin contract 4: `build` takes the place of `preset`. It writes `.htmlvalidate.mjs` for each package
under `.gragas/presets/html-validate/` and asks for one `extends` line in the package's own config. The root package's
file says `root: true`.

html-validate's config names no files, so what a rule asks of some files only holds in every file of the package, and a
decision of a folder below a package does not reach that folder. Both are named under `not_done`. So is a rule the
folder above holds that a package does not ask, since html-validate reads that folder's config too. A package's file
switches off such a rule where the project left out, or put at report, every rule behind it for that package. A rule at report is also
listed in `htmlvalidate.shown.json`.

`plan` reads the root's built file for a config that names it, so `entries` can print such a config. A findings run
is not given the file, and refuses such a config by name. `compare` is not provided.

`gragas plugin test` holds no build case whose packages ask different values (37-build). Its round-trip check reads
every package's built file back with one recorded run of the tool, the run in the first `entries` case of that version,
and this plugin reads its entries from what the tool prints. The packages that differ from that run are reported as not
read back. The case is in `_npm/testdata` instead, where the real html-validate prints each package's own file.

## 3.0.2

Update from 3.0.1. The manifest file is `plugin.json`. Nothing else changes.

## 3.0.1

Update from 3.0.0.

- 3.0.1 names html-validate's script rightly in its manifest. gragas doesn't read that name to start the tool.
