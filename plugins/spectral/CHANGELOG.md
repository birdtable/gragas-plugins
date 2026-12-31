# Changelog of the spectral plugin

## 4.0.0

Since 3.0.1.

- `build` writes the config and `compare` reads the project's own.
- The lines of the project's `project.yaml` are merged into the built ruleset, rule by rule.
- Built on gragas-plugin-sdk at commit 3b464163.
- A ruleset in JavaScript is always "not judged".
- The ruleset is found under each name Spectral takes, with or without the leading dot.
- A rule on trial is written at `warn`, and `compare` asks a warning of it.
