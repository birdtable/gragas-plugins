# Changelog of the vitest plugin

## 1.0.0

The first version, on plugin contract 4 and gragas-plugin-sdk at commit 8f9dd672. It writes no file into the project: it shows a reference file
that Vitest does not read, and compares the project's config, read as text, with the `passWithNoTests`, `coverage.provider` and `globals` entries.
