# zizmor

## 5.1.0

Since 5.0.0. It needs the gragas that reads `wiring.judges`.

- Built on gragas-plugin-sdk at commit 3b464163.
- A weaker line of `compare` says the whole list it judged, so the line changes with any member.

**Changed**

- In a project that is a folder of its repository, `check` looks for zizmor's config files at the repository's root too
  (`config.at_repository`): zizmor takes them from there.
- The manifest says which files the run line collects by itself (`wiring.judges`): the workflows, action files, Dependabot file and pre-commit files. gragas asks for no hook line
  and no CI step of zizmor while no file matches one, and says so.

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
