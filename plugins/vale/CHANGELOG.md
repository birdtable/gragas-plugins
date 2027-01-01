# Changelog of the vale plugin

## 4.0.0

Since 3.0.1. The plugin builds `shared.vale.ini` from the entries of every folder of the project. It
is built on gragas-plugin-sdk at commit 3b464163.

- An entry that carries a Vale rule in its options gets that rule written to `styles/<Style>/<Rule>.yml` beside the
  built file, where the rule is a kind that is data.
- A rule is on in every folder or in none: what a folder asks otherwise is named as not done.
- `gragas explain` and `gragas check` read the project's own Vale config for the keys a rule of the rule book binds.
- A rule given a warning is written as one.
- What is at report, or waits for a person, is written to `shown.json`.
- The lines of the project's `project.ini` are merged into the built file, key by key.
- A `.vale.ini`, `_vale.ini`, `vale.ini` or `.config/vale.ini` at the project's root, which Vale takes by itself, is
  a finding of `gragas check`.
- The manifest says that the plugin reads other files of the project: the styles and the `.vale-config` of the config.
