# ast-grep

The ast-grep plugin (contract 3) is the SDK's declarative one over one file of rules, with a merge of its own.

- **`rules.yml` is rendered output, never edited by hand.** It is the one file gragas places in `.gragas/presets/ast-grep/`:
  one rule to a YAML document, opened by `---`, each document the rule's JSON object (YAML takes JSON, so the pinned
  ast-grep reads many rules from one file). Edits go in `project.json`.
- **`project.json` is the project's own rules**, `{"rules": [ ... ]}`. The engine sends it to the merge at the path of the
  manifest's `merge.file`, `rules.yml`, not at `project.json`; the merge refuses a project file at any other path. The merge (`merge.go`) is the SDK's `Merge` with the list
  key `/rules` by `id`: a project rule with the id of a preset rule is merged into it where it stands, member by member: the project wins at
  every value both name, and a member only the preset names stays, so a project's `rule: {kind: ...}` keeps the preset's
  `pattern` beside it and both must hold (they are ANDed). Any other rule is added after. The plugin writes no merge code of its own; it reads the preset's documents as JSON,
  calls `Merge`, and renders `rules.yml` again, which is a format step.
- **The tool is pointed at the file by `ruleDirs`** (`setting` in `manifest.json`), or run on it by `--rule`.
- The pinned ast-grep 0.51.0 reads a JSON rule file, one rule to a file or many to a file as `---` documents; it does not read
  a list of rules as one JSON value. `multidoc_test.go` runs the real tool over the rendered file, through `--rule` and through
  the `ruleDirs` of an `sgconfig.yml`, and the merged same-id rule is the one that fires. It needs the pinned binary at
  `.tools/bin/ast-grep` (`gragas-dev fetch ast-grep -C . --platform <os>/<arch>`).

`manifest.json` holds one delivery, `place`. The plugin's cases are in `3.0.0/testdata/cases/` (`go test -update` writes a
response from the plugin's own answer, to be read before it is committed). They hold plan, entries, findings (planted, clean, tool failure) and preset, with a golden and a recording of the real tool; the merge is held by `merge_test.go` and `multidoc_test.go`, since the pinned `gragas plugin test` reads no merge case. The wasm is built with:

    GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-buildid= -s -w" -o 3.0.0/plugin.wasm .

and its sha256 is the `wasm` line of the manifest.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's ast-grep rules with its
rules yet: when a rule binds ast-grep, it prints
`ast-grep: no reader is held for this tool, so its rules were not checked`.

- `gragas preset` writes `rules.yml` from the rulebook's bindings.
- `gragas prove` runs the rules' example pairs with that preset. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.
