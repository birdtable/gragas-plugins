# Changelog of the gitleaks plugin

## 6.0.0

Since 5.0.0.

- `build` writes the config and `compare` reads the project's own. The project's `.gitleaks.toml` extends the built file by
  `[extend] path`, and the run line names no `--config`.
- Built on gragas-plugin-sdk at commit 8f9dd672.

## 5.0.0

Since 4.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds. The manifest names the tool's config file and the comments that turn a finding off.

The preset refuses an entry of a target the plugin does not check, by name.
