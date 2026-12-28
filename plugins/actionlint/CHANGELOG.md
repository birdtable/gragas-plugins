# Changelog of the actionlint plugin

## 5.0.0

The plugin speaks plugin contract 4, on gragas-plugin-sdk v0.15.1. It builds `actionlint.yaml` with the runner labels
and config variables of the project's own file, and compares that file with the entries: an ignore pattern is
weaker.
gragas does not compare a project's own file below `.github/`.

## 4.0.0

Since 3.0.0. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.
