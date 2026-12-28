# Changelog of the lychee plugin

## 5.0.0

Since 4.0.0. A major version: the plugin builds `shared.lychee.toml` from the entries of every folder of the project,
and compares the project's own `lychee.toml` with them. It is built on gragas-plugin-sdk v0.16.0.

- lychee has one config for a whole run, so the built file holds the entry of the root, or of the first folder where
  the root has none. What another folder asks otherwise is named as not done.
- lychee has no warning level and no setting that turns its link check off: a rule left out, warned or at report is
  named as not done.
- What is at report, or waits for a person, is written to `shown.json`.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of a target the plugin does not check, by name.
