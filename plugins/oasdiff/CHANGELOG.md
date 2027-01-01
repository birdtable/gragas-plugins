# oasdiff

## 5.0.0

Since 4.0.0. The plugin builds the severity levels file from the entries of every folder of the
project. It is built on gragas-plugin-sdk at commit 3b464163.

- A rule is on in every folder or in none: what a folder asks otherwise is named as not done.
- A rule given a warning is written as one.
- What is at report, or waits for a person, is written to `shown.json`.
- The lines of the project's `project.txt` are merged into the built file, one check id at a time.
- A `.oasdiff.*` or `oasdiff.*` config at the project's root, which oasdiff takes by itself, is a finding of
  `gragas check`.
- The entry `default-levels` keeps the levels oasdiff gives its checks by itself, and `gragas check` holds a
  project's own line to them.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of a target the plugin does not check, by name.

## 3.0.0

The first release: the breaking changes oasdiff 1.45.0 finds between the two descriptions of an example file.
