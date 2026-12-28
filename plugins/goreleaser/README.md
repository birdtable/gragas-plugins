# goreleaser

GoReleaser can include no other file, so this plugin places a reference file GoReleaser does not read,
`.gragas/presets/goreleaser/goreleaser.yaml`, and `gragas check` compares the project's own config with the entries. No
run of GoReleaser is judged, which every rule's `not_done` says.

| entry | value | what the project's config is held to |
| --- | --- | --- |
| `archives` | a list of file names | every archive but a meta one holds a file of each name |
| `changelog.disable` | `true` or `false` | `changelog.disable` is that value, `false` when unset |

With no `files` an archive takes GoReleaser's defaults, which are `LICENSE*`, `README*` and `CHANGELOG*`; an archive of
the bare binary holds no other file. An entry with no value is not done. A `changelog.disable` written as a template
can answer either way, so it is weaker than any value.

An override in `format_overrides` that makes one platform a bare binary is weaker, since that download holds no
other file. A project with no GoReleaser config has every rule asked reported as missing.
