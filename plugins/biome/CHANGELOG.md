# Changelog of the biome plugin

## 1.0.0

The first release.

- Biome 2.6.7 up to 2.6.12 over JavaScript, TypeScript, Vue, Svelte and Astro files, with only the bound rules on. `build` writes `run.mjs`, which
  the run line starts, and `rules.json`, the config it names. The run line ends in `--config-path` and that file, and the
  script is red on any other words.
- A project's own Biome file stays, and `compare` says how it stands against the bound rules.
- `biome-ignore` comments are listed.
- A project can hold a named file to a higher number than the rules', in `project.json`: `compare` names each such line as
  weaker, and the run fails once a line has expired or names a file that is not there.
