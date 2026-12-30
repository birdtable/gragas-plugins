# goreleaser

GoReleaser can include no other file, so this plugin places a reference file GoReleaser does not read,
`.gragas/presets/goreleaser/goreleaser.yaml`, and `gragas check` compares the project's own config with the entries. No
run of GoReleaser is judged, which every rule's `not_done` says.

| entry | value | what the project's config is held to |
| --- | --- | --- |
| `archives` | a list of file names | every archive but a meta one holds a file of each name |
| `changelog.disable` | `true` or `false` | `changelog.disable` is that value, `false` when unset |

With no `files` an archive takes GoReleaser's defaults, which are `LICENSE*`, `README*` and `CHANGELOG*`; an archive of
the bare binary holds no other file. An entry with no value is not done. A `changelog.disable` written as a string with
`{{` is a template, which can answer either way; another string is read as GoReleaser reads it. A `files` pattern with
`**` or `{a,b}` is one this plugin does not read, and it matters only for a file that begins as the pattern does.
What cannot be told is an `unseen` row, neither weaker nor held.

An override in `format_overrides` that makes one platform a bare binary is weaker, since that download holds no
other file. Asked with no config, the plugin reports every rule asked as
missing.

A project's own lines are not taken yet: with `.gragas/presets/goreleaser/project.yaml` there, the build is refused.
