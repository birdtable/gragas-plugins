# Changelog of the lychee plugin

## 5.0.0

Since 4.0.0. The plugin builds `shared.lychee.toml` from the entries of every folder of the project.
It is built on gragas-plugin-sdk at commit 3b464163.

- `report`: the dead links of a report of `lychee --format json`, counted by rule and file.
- lychee has one config for a whole run, so the built file holds the entry of the root, or of the first folder where
  the root has none. What another folder asks otherwise is named as not done.
- lychee has no warning level and no setting that turns its link check off: a rule left out, warned or at report is
  named as not done.
- What is at report, or waits for a person, is written to `shown.json`.
- The lines of the project's `project.toml` are merged into the built file, key by key, a list whole.
- `compare` names a `scheme`, `include`, `extensions`, `remap` or `fallback_extensions` that checks less as weaker.
- A rule on trial is named as not done: lychee has no warning level, so it fails a run.
- The manifest says that the plugin reads other files of the project: `.lycheeignore` and `.lycheecache`.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of a target the plugin does not check, by name.
