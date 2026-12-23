# ast-grep

The ast-grep plugin (contract 3) is the SDK's declarative one over one file of rules, with a merge of its own.

- **Where the rules are read from.** A project that installed the release's package reads `presets/ast-grep/rules.yml`
  in it, and nothing is placed. A project without the package (a Go project), or with a `project.json` of its own, has
  the file placed. `ruleDirs` names whichever folder holds it, and `gragas check` goes by what the lock holds.
- **`rules.yml` is rendered output, never edited by hand.** It is the one file gragas places in `.gragas/presets/ast-grep/`:
  one rule to a YAML document, opened by `---`, each document the rule's JSON object (YAML takes JSON, so the pinned
  ast-grep reads many rules from one file). Edits go in `project.json`.
- **`project.json` is the project's own rules**, `{"rules": [ ... ]}`. The engine sends it to the merge at the path of the
  manifest's `merge.file`, `rules.yml`, not at `project.json`; the merge refuses a project file at any other path. The
  merge (`merge.go`) is the SDK's `Merge` with the list key `/rules` by `id`, and a project's rules are added after the
  preset's. **A rule of the preset is not the project's to change:** a project rule with its id may only repeat it. One
  that changes a member, or adds one (a `kind`, `ignores`, `files`), is refused by the rule's id. Give the project's
  rule its own id, and turn a rule off by gragas's exemption or rung. The plugin reads the preset's documents as JSON,
  calls `Merge`, and renders `rules.yml` again, which is a format step.
- **The tool is pointed at the file by `ruleDirs`** (`setting` in `plugin.json`), or run on it by `--rule`.
- The pinned ast-grep 0.51.0 reads a JSON rule file, one rule to a file or many to a file as `---` documents; it does not read
  a list of rules as one JSON value. `multidoc_test.go` runs the real tool over the rendered file, through `--rule` and through
  the `ruleDirs` of an `sgconfig.yml`, and every merged rule fires. It needs the pinned binary at
  `.tools/bin/ast-grep` (`gragas-dev fetch ast-grep -C . --platform <os>/<arch>`).

A run places an `sgconfig.yml` of its own in the scratch folder, with `ruleDirs: []`, and names it by `--config`, so
ast-grep searches for none above that folder. Every fixture is a file, named by its path on the command line, so no
`.gitignore` or `.ignore` file hides one, and a fixture named `sgconfig.yml` or `sgconfig.yaml` is refused.

ast-grep passes over a file of a language no rule names, without a word, so such a file, and one whose extension it
does not know, is refused by name before the run (`reads.go`). It exits 1 when a rule of severity `error` matched, so
an exit of 1 with no such match read is a run that did not run. A rule's own `files` and `ignores` globs can still take
it away from a file whose language it names. A `rules.yml` of more than 1 MiB is refused: the engine sends it without
its bytes.

`plugin.json` holds one delivery, `place`, and says that the tool extends an installed build too. The plugin's cases
are in `4.0.0/testdata/cases/` (`go test -update` writes a
response from the plugin's own answer, to be read before it is committed). They hold plan, entries, findings (planted, clean, tool failure) and preset, with a golden and a recording of the real tool; the merge is held by `merge_test.go` and `multidoc_test.go`, since the pinned `gragas plugin test` reads no merge case. The wasm is built with:

    GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-buildid= -s -w" -o 4.0.0/plugin.wasm .

and its sha256 is the `wasm` line of the manifest.

## What works today

`gragas check` reads the rule files below the `ruleDirs` and `utilDirs` of the project's `sgconfig.yml` and compares
them with the rules the rulebook binds to ast-grep. With `languageGlobs`, `languageInjections` or `customLanguages`
set, it says of no rule that it is held.

- `gragas preset` writes `rules.yml` from the rulebook's bindings.
- `gragas prove` runs the rules' example pairs with that preset. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.
