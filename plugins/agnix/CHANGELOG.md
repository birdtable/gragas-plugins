# Changelog of the agnix plugin

## 5.0.2

Since 5.0.1.

- Built on gragas-plugin-sdk at commit 3b464163.

## 5.0.1

Since 5.0.0. It is the only version the folder holds.

**Changed**

- A rule set to warn that shares its key with a rule kept an error is in `not_done`: agnix has one level for a key.

## 5.0.0

A major version: the plugin is on contract 4. It builds `shared.agnix.toml` from the entries with the project's
`.gragas/presets/agnix/project.toml` over them, and compares that file with the entries.

## 4.0.1

Update from 4.0.0. The manifest names the config files the tool takes by itself.


## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry of another target than prose, where it left it out.
