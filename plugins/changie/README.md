# changie

A changie config can include no other file, so this plugin places a reference file changie does not read,
`.gragas/presets/changie/changie.yaml`, and `gragas check` compares the project's own config with the entry. No run of
changie is judged, which every rule's `not_done` says.

| entry | value | what the project's config is held to |
| --- | --- | --- |
| `unreleasedDir` | a folder's name | `unreleasedDir` is that folder |

An entry with no value is not done.

Asked with no config, the plugin reports every rule asked as missing.

A project's own lines are not taken yet: with `.gragas/presets/changie/project.yaml` there, the build is refused.
