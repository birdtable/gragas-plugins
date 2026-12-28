# zizmor

## 5.0.1

Since 5.0.0.

- Built on gragas-plugin-sdk v0.17.0.

## 5.0.0

Since 4.0.0. A major version: a project that was green can turn red. It is the only version the folder holds.

**Changed**

- The manifest names `.github/zizmor.yml` and `.github/zizmor.yaml` beside the two names at the root, in the order zizmor
  reads them.
- `gragas check` reports each of them that a project keeps, whatever it sets, also one that sets nothing of the
  rulebook's: zizmor takes it by itself when it runs without `--config`. Move its lines to
  `.gragas/presets/zizmor/project.yml` and delete it.
- It needs gragas 0.8.1 or later.

## 4.0.0

The plugin speaks plugin contract 4, on gragas-plugin-sdk v0.15.1. It builds `zizmor.yml` from the entries and the
project's own file, and compares that file with the entries.
gragas does not compare a project's own file below `.github/`.
