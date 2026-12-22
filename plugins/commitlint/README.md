# commitlint

The commitlint plugin of plugin contract 3, for commitlint 21 from 21.3.0. One entry for each rule; a fixture is a
file holding one commit message, given to commitlint on stdin.

- **The config is `.commitlintrc.json`, with rules of its own.** `extends` and `plugins` are refused by name: each
  makes commitlint load code and run it. So is every other key but `rules`, `defaultIgnores`, `helpUrl` and
  `$schema`.
- **The plugin places one program, `formatter.mjs`.** commitlint 21 has no JSON report of its own, so the run passes
  `--format` this file, which prints commitlint's report object and reads, writes and fetches nothing. Its bytes are
  in `plugin.wasm`, so the bundle's digest covers them. It is tied to the report form of 21.x, which is why the tool
  range stops below 22. Output that is not that report fails the check with the tool's own text.
- A message's `#` comment lines are linted as text: git's own stripping of them is not applied.
