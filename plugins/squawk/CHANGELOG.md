# Changelog of the squawk plugin

## 5.0.0

Since 4.0.1. The plugin builds `squawk.toml` from the entries of every folder of the project. It
is built on gragas-plugin-sdk at commit 8f9dd672.

- Squawk has one config for a whole run and no warning level. What a folder or a level asks beyond that is named as
  not done.
- What is at report, or waits for a person, is written to `shown.json`.
- The lines of the project's `project.toml` are merged into the built file: a list it writes is the whole list.
- A rule on trial is named as not done: squawk has no warning level, so it fails a run.

## 4.0.1

Update from 4.0.0. The manifest names the config files the tool takes by itself.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of a target the plugin does not check, by name.
