# Changelog of the goreleaser plugin

## 1.0.0

The first version, on plugin contract 4 and gragas-plugin-sdk at commit 8f9dd672. It builds a reference file, `goreleaser-reference.yaml`,
that GoReleaser does not read,
and compares the project's own config with the `archives` and `changelog.disable` entries.

A `changelog.disable` written as a template, and a wanted file that only a `**` or `{a,b}` pattern could hold, are
`unseen` rows of a comparison, and so is a config with `includes`.
