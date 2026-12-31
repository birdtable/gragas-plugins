# Changelog of the actionlint plugin

## 6.1.0

Since 6.0.0. It needs the gragas that reads `wiring.judges`.

- Built on gragas-plugin-sdk at commit 8f9dd672.
- A weaker line of `compare` for a path's `ignore` says its patterns, so the line changes with any of them.

**Changed**

- In a project that is a folder of its repository, `check` looks for actionlint's config files at the repository's root too
  (`config.at_repository`): actionlint takes them from there.
- The manifest says which files the run line collects by itself (`wiring.judges`): the workflows. gragas asks for no hook line
  and no CI step of actionlint while no file matches one, and says so.

## 6.0.0

Since 5.0.0. A major version: a project that was green can turn red. It is the only version the folder holds.

**Changed**

- The manifest names `.github/actionlint.yaml` and `.github/actionlint.yml`, the two files actionlint takes by itself, in
  its order.
- `gragas check` reports each of them that a project keeps, whatever it sets, also one that sets nothing of the
  rulebook's: actionlint takes it by itself when it runs without `-config-file`. Move its lines to
  `.gragas/presets/actionlint/project.yml` and delete it.
- It needs gragas 0.8.1 or later.

## 5.0.0

The plugin speaks plugin contract 4, on gragas-plugin-sdk v0.15.1. It builds `actionlint.yaml` with the runner labels
and config variables of the project's own file, and compares that file with the entries: an ignore pattern is
weaker.
gragas does not compare a project's own file below `.github/`.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.
