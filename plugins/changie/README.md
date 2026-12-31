# changie

A changie config can include no other file, so gragas writes no config changie reads: it writes a reference file,
`.gragas/presets/changie/changie.yaml`, which changie never reads, and `gragas check` compares the project's own config
with the entry. No run of changie is judged, which every rule's `not_done` says.

| entry | value | what the project's config is held to |
| --- | --- | --- |
| `unreleasedDir` | a folder's name | `unreleasedDir` is that folder |

An entry with no value is not done.

A config that does not parse as YAML, or has a value of the wrong type, is **unread** by the comparison, and its entry can't be read, with the reason.
Asked with no config, the plugin reports every rule asked as missing.
