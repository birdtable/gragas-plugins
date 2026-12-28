# Changelog of the spectral plugin

## 4.0.0

Since 3.0.1.

- `build` and `compare` take the place of `preset`.
- Built on gragas-plugin-sdk v0.17.0.
- A check that passed may now fail or say "not judged": `compare` reads the project's ruleset. A ruleset in JavaScript is
  always "not judged".
- The ruleset is found under each name Spectral takes, with or without the leading dot.
