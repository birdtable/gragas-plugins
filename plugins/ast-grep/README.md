# ast-grep

The ast-grep plugin (contract 4) is the SDK's declarative one over one file of rules, with a build and a compare of its own.

- **`build` writes `rules.yml`** (`build.go`) into `.gragas/presets/ast-grep/`, one rule to a YAML document, opened by
  `---`, each document the rule's JSON object (YAML takes JSON, so the pinned ast-grep reads many rules from one file).
  It is rendered output, never edited by hand. The project's `sgconfig.yml` names the folder in `ruleDirs`, a line
  `build` asks the project to add. A rule is held to the folders that have it by its own `files` and `ignores`, which
  ast-grep counts from `sgconfig.yml`'s folder. What one rule of an id cannot carry for some folders only is named in
  `not_done`, and the rule runs wider there: the build is not refused for two packages that differ, nor for two
  entries of one package. Where they differ in level, the rule is written at the stricter one; `compare` then answers
  "missing" for the package that asked for the softer one, though the rule runs there. A package below another is
  judged by its own entry wherever one rule can say it, and named where it cannot. A rule whose own document has
  `files` keeps them, said in `not_done`; its own `ignores` are kept beside the ones build adds. A rule at report is in no built file, and stands in `shown.rules`, a rule file of the rules at report and the values that wait, which `gragas` prints a line to run. A rule at report in one folder of a package runs on the whole package there.
- **The project's own rules stay in its own files** and are never merged in. `compare` (`compare.go`) reads them
  against the rulebook's entries, a rule by its id: covered, weaker, stricter or extra. A rule of the same id that
  matches something else is unread, never covered.
- The pinned ast-grep 0.51.0 reads a JSON rule file, one rule to a file or many to a file as `---` documents; it does not read
  a list of rules as one JSON value. `multidoc_test.go` runs the real tool over the rendered file, through `--rule` and through
  the `ruleDirs` of an `sgconfig.yml`, and every written rule fires. It needs the pinned binary at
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
are in `5.0.1/testdata/cases/` (`go test -update` writes a
response from the plugin's own answer, to be read before it is committed). They hold plan, entries, findings (planted, clean, tool failure), build and compare, with a golden and a recording of the real tool; `merge_test.go`
and `multidoc_test.go` hold the written file. The wasm is built with:

    GOOS=wasip1 GOARCH=wasm CGO_ENABLED=0 go build -trimpath -buildvcs=false -ldflags="-buildid= -s -w" -o 5.0.1/plugin.wasm .

and its sha256 is the `wasm` line of the manifest.

## A report of your own run, and comments

`report` counts the list of `ast-grep scan --json` by rule and file, under the rules bound to each rule id for that file.

`comments` lists `ast-grep-ignore` comments, each with the lines it covers: one alone on its line the next line, one
after code its own, and one on the first line with an empty line below it the whole file. A comment after a statement
of several lines is listed with its own line, though ast-grep covers that statement from its first. The lines are held
to ast-grep 0.51.0 on JavaScript and Python. Other languages are read by their comment marks alone. Strings are not
told from code, so a mark inside one is listed too. A mark's text ends where the next mark starts, and a list that the
cut leaves unread is listed for every rule. A text past 4096 bytes is cut. The files read are those ast-grep
scans by their ending, but for `.env`, which would hand the plugin a file of secrets; one a project adds by
`languageGlobs` is not read either.

## What works today

`gragas check` reads the rule files below the `ruleDirs` and `utilDirs` of the project's `sgconfig.yml` and compares
them with the rules the rulebook binds to ast-grep. With `languageGlobs`, `languageInjections` or `customLanguages`
set, it says of no rule that it is held.

- `gragas build` writes `rules.yml` from the rulebook's bindings.
- A rule on trial is written as a warning and one at info as a hint, and `compare` looks for that, in the built file
  and in a project's own copy.
- The run line gragas asks a project for is `node_modules/.bin/ast-grep scan --no-ignore hidden`, over the whole project.
  Without the flag `ast-grep` skips hidden folders, and a rule about a file in `.github/` is never read. A CI line
  without it does not count.
- `gragas prove` runs the rules' example pairs with that file. If it says that it leaves the tool out, name the
  level with `--level`.
- `gragas plugin record` records a run of the tool.
