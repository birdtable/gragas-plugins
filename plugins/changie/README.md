# changie

A changie config can include no other file, so this plugin places a reference file changie does not read,
`.gragas/presets/changie/changie.yaml`, and `gragas check` compares the project's own config with the entry. No run of
changie is judged, which every rule's `not_done` says.

| entry | value | what the project's config is held to |
| --- | --- | --- |
| `unreleasedDir` | a folder's name | `unreleasedDir` is that folder |

An entry with no value is not done.

A project with no changie config has every rule asked reported as missing.
