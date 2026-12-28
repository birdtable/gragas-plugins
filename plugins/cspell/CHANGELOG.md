# Changelog of the cspell plugin

## 4.0.0

Since 3.0.1.

- `build` and `compare` take the place of `preset`. The project's config imports the built file, and the run line names no
  `--config`.
- Built on gragas-plugin-sdk v0.17.0.
- A check that passed may now fail or say "not judged": `compare` reads the project's config.
