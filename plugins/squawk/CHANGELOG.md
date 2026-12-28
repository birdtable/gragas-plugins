# Changelog of the squawk plugin

## 5.0.0

Since 4.0.1. A major version: the plugin builds `squawk.toml` from the entries of every folder of the project, and
compares the project's own config with them. It is built on gragas-plugin-sdk v0.16.0.

- Squawk has one config for a whole run and no warning level. What a folder or a level asks beyond that is named as
  not done.
- What is at report, or waits for a person, is written to `shown.json`.

## 4.0.1

Update from 4.0.0. The manifest names the config files the tool takes by itself.


## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of a target the plugin does not check, by name.
