# Changelog of the goreleaser plugin

## 1.0.0

The first version, on plugin contract 4 and gragas-plugin-sdk at commit 8f9dd672. It builds a reference file GoReleaser does not
read, and compares the project's own config with the `archives` and `changelog.disable` entries.

A `changelog.disable` written as a string, and an archive whose files are taken by a `**` or `{a,b}` pattern, are
`unseen` rows of a comparison.
