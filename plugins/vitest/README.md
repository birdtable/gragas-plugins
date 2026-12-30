# vitest

A Vitest config is a program, so this plugin places a reference file Vitest does not read,
`.gragas/presets/vitest/vitest.yaml`, and `gragas check` reads the project's own config **as text** and compares it
with the entries. Nothing of the project's is run. No run of Vitest is judged, which every rule's `not_done` says.

| entry | value | what the config is held to | where the config does not name it |
| --- | --- | --- | --- |
| `passWithNoTests` | true or false | `test.passWithNoTests` | `false` |
| `coverage.provider` | a provider's name | `test.coverage.provider` | `v8` |
| `globals` | true or false | `test.globals` | `false` |

The defaults are the same in Vitest 3, 4 and 5.

## What is read

Judged only: a file of imports and one default export, which is an object literal or `defineConfig` of `vitest/config`
or `vite` around one, with `test` a literal object in it and each setting a plain literal. Anything else is
**unseen**: a spread, a computed key, a call, a condition, a name, `mergeConfig`, a function, a key that stands twice,
another statement, `test.projects`, `test.workspace`, or a workspace or projects file. gragas says so and ends no run
for it, and what was seen is still held. A setting written after a spread or a computed key is seen, and so is the
last of a key written twice. Beside `test.projects` or `test.workspace`, `passWithNoTests` and `coverage.provider` are
held, which no project can set, and `globals` is not.

A file that could not be read is **unread**, which is not a pass: past 256 KiB or 64 levels of nesting, or text the
plugin cannot split, such as an unended string or a slash it cannot tell apart.

In a folder `vitest.config.*` goes before `vite.config.*`. Two configs of the name that counts are both unseen.
Asked with no config, the plugin reports every rule asked as missing.

## What is not seen

A flag on the command, such as `--passWithNoTests` or `--coverage.provider`, a config passed with `--config` under
another name, and what a plugin the config imports changes when Vitest runs.

A project's own lines are not taken yet: with `.gragas/presets/vitest/project.yaml` there, the build is refused.
