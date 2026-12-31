# Changelog of the cspell plugin

## 4.0.0

Since 3.0.1.

- `build` writes the config and `compare` reads the project's own. The project's config imports the built file, and the run line names no
  `--config`.
- Built on gragas-plugin-sdk at commit 3b464163.
- What `compare` cannot judge in the project's config is "not judged".
