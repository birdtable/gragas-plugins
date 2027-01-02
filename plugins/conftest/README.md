# conftest

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run names
those folders where they were read and places no file, and the findings come from `conftest test --output json`. A run that gives no result for a file it
named (with `combine`, no `Combined` result), or that exits 1 and raises nothing, did not run. Its keys are read in lower case, as
Conftest reads them. A policy path that holds `*`, `?`, a bracket, a brace or a colon is refused: the plan reads
its files by a glob, which takes these as signs where Conftest does not. A
policy path or a namespace that holds a comma, a quote or a line break is refused too: Conftest splits a value there.
A policy folder with exceptions is not read: Conftest takes a rule's failures out where an
`exception` rule names it, so the rule may never fire. The plugin refuses the word `exception` in the code of a file of
a namespace it reads (a comment or a string that holds it is read). In a file of a package above such a namespace it
refuses the next part of that namespace's name outside every bracket with no dot before it: a rule that reaches into
the package below stands there, however it is written. It also refuses a package named `exception` below such a
namespace, a package line it cannot read, a string that does not end and a template string.
This is a limit of reading a policy without Rego's parser, not a promise that every other way to switch a rule off is
found.
The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).

Keys of `conftest.toml`: `policy`, `namespace`, `all-namespaces` and `combine` are served. The run passes `--policy`,
and `--namespace` or `--all-namespaces`, with what the plugin read. With `combine` the run wants one result, `Combined`.
These are read past: `output` and `no-color` (the run's own `--output json` and `--no-color` win), `no-fail` (it changes
the exit code only: the findings are read from the output), `quiet` (a run that prints no results did not run),
`suppress-exceptions`, `junit-hide-message`, `github-hide-passed`, `trace`, `strict`, `rego-version`,
`show-builtin-errors`, `tls` and `stdin-filename`. Every other key is refused by its name. Of those, `update`, `data`,
`capabilities`, `proto-file-dirs`, `parser`, `ignore` and `fail-on-warn` pass at their default: empty, or `false`.
A namespace that holds `*`, `?`, `[` or a backslash is refused: name each namespace in full, or set `all-namespaces`.

A run is refused over a policy with exceptions, as the entries are, and an answer that holds exceptions did not run.

## What works today

- `build` writes the rulebook's policies (below), and `gragas check` holds each placed one to the rule that binds it:
  its level and its options, the policy's text among them. An edited policy is a finding.
- The project's own policies are not compared with the rules: `compare` has nothing to say of a project's files.
- `gragas plugin record` records a run of the tool.

## The rulebook's policies

An entry of the rulebook is one policy: its key is `<name>`, and its options hold `rego`, a text in package
`gragas.<name>` with no `exception`, and with `deny` or `violation` rules where the entry is at error, or `warn` rules where it is
at warning: the run line's exit code comes from that word alone. The other word stands nowhere after the `package`
line, not even as a variable's name; comments and strings are free. A project that sets such an error to `warn` is told it is not done. `build` writes it to
`.gragas/presets/conftest/<name>.rego`, with an empty config `c.toml`, a capabilities file `caps.json` and the start script
`run.sh`, which the run line `sh .gragas/presets/conftest/run.sh` starts. The script takes git's list of files and starts
Conftest once, naming each policy file: a file added to that folder is not loaded, and a missing one ends the run red.
A rule on trial whose policy has a `deny` is told it is not done, since it ends the run red. So are an entry's
`exempt`, and an entry that one package alone has. A policy of the project's own takes another package than `gragas`,
and runs apart, as above.

`entries` reads a placed policy back with its options. It does the same for a bare `<name>.rego` among the files of a
config that starts with the header `build` writes; no run takes a policy from there.

An entry names its files in `files`: patterns as git's `:(glob)` reads them, counted from the root, of letters, digits
and `/ . _ - *` alone, with no empty part, `.` or `..`. A build refuses an entry without one and any other pattern. In a
package, a pattern starting `**/` is held to the package's folder, and the folder takes the same signs.

A policy's options may also hold `list`, and the one word served is `pnpm-licences`: the script then makes pnpm's list
of the licences of every project's packages (`pnpm -r licenses list --json`) in a folder of its own, and hands it to the
run as one more input, which every policy of the run sees. The policy that judges it takes exactly one path that starts
with `/`, or on Windows with a drive letter and `/` (`^([A-Za-z]:)?/`, since Git's shell hands Conftest `C:/...`),
and ends with `/pnpm-licences.json`, so no file git tracks stands in for it, and it denies an empty list, the
licence `Unknown`, and a dependency a `package.json` declares, under `dependencies` or `devDependencies`, that the list
does not hold: a `pnpm-workspace.yaml` written in braces gets past the script's look, and pnpm 11 then leaves a kind
out, which only that comparison finds. The script keeps the
project's `.pnpmfile.cjs` out, sets `optional`, `dev` and `production` over the project's settings, and ends red where
`pnpm-workspace.yaml` starts a line with `only`, `dev` or `production`, so take those out of that file. It ends with Conftest's own exit code, and red where pnpm fails or
writes nothing. So:

- the named files go to Conftest on one command line, which Windows keeps short: 800 of them passed there, and 3,000
  ended 126 with `Argument list too long`;
- the project needs pnpm, and its installed packages; pnpm may fetch the release that `packageManager` names;
- packages made for another system than the one it runs on are not in the list;
- a proof judges its fixture, named `pnpm-licences.json`, and does not start pnpm.

A policy's options may also hold `report`, one of `agnix`, `dependency-cruiser`, `go`, `lychee`, `node`, `playwright` and
`vitest`, and `today: true`.
The script then hands the run one more input for each: a copy of the report named `report-<word>.json` (`.xml` for
Node), and `today.json`, `{"today": "YYYY-MM-DD"}`, the day in UTC. As with the licence list, a policy takes exactly one
path that starts with `/`, or on Windows with a drive letter and `/` (`^([A-Za-z]:)?/`), and ends with that name. One report serves a whole project, at a fixed path below the folder
the script runs in, written by the project's own line before the gate, in CI in the same job:

| word | path | the line that writes it |
| --- | --- | --- |
| `go` | `reports/go.json` | `go test -json ./... > reports/go.json` |
| `vitest` | `reports/vitest.json` | `vitest run --reporter=json --outputFile=reports/vitest.json` |
| `playwright` | `reports/playwright.json` | `PLAYWRIGHT_JSON_OUTPUT_NAME=reports/playwright.json playwright test --reporter=json` |
| `node` | `reports/node.xml` | `node --test --test-reporter=junit --test-reporter-destination=reports/node.xml` |
| `lychee` | `reports/lychee.json` | `lychee --format json --output reports/lychee.json .` |
| `dependency-cruiser` | `reports/dependency-cruiser.json` | `depcruise src --output-type json --output-to reports/dependency-cruiser.json` |
| `agnix` | `reports/agnix.json` | `agnix --format json . > reports/agnix.json` |

dependency-cruiser's `summary.totalCruised` counts modules, not files; agnix's `files_checked` counts the files it knows.
The `depcruise` line reads the project's own `.dependency-cruiser.js`; a project without one adds `--no-config`.

The folder `reports` is in no folder's place by a link and has no `.git`. A run ends red where an asked report is not
there, is empty, is a link, is in git, is dated later than now, or is older than a file git tracks or would take (the
report paths left out), or where a tracked file is gone. Go's lines reach a policy as the elements of one array,
so each is an item of the input. A Node report whose last line is not `</testsuites>` is red. What the report says is
the policy's to judge: a policy without those lines proves less.

Git ignores what a runner writes after its report, such as Playwright's `test-results`, or the report is older than a
new file.

What stays unseen:

- a file deleted or renamed, where git was told of it, and a file put back with an older time;
- a file changed inside a submodule, since git lists the submodule's folder alone;
- a report brought by a cache or an artifact, a run narrowed to some tests or packages, and that a report is whatever
  the project's own line wrote;
- Vitest's report leaves out errors outside a test, so the test line's own exit code has to end the job;
- Node's report cannot tell an empty `describe` from a test;
- the gate's line must not be cached, since the same commit can be green today and red tomorrow, and the day is UTC's.

The script needs `find`, `xargs`, `cat`, `cp`, `date` and `rm` for these, as a shell on Linux, macOS or Git for Windows
has them.

A policy's options may hold `"read": "lines"`: it judges the text of its files, whatever their ending. Conftest's own
reader of lines crashes on a line ending in a backslash, so the script writes the files that such a policy's patterns
name into one document, `gragas-text.json`, and hands it to the run. Each file is one item of the input:

- its `path` is the document's, so the policy takes the items whose `path` matches
  `^([A-Za-z]:)?/.*/gragas-text\.json$`, and no tracked file stands in for it;
- its `contents` is `{"path": "./<file>", "contents": "<the whole text>"}`. Line ends stay as they are;
- a binary file, one with a NUL byte, is `{"path": ..., "binary": true}` with no `contents`, which the policy decides
  about. A link counts as the file it points at;
- a byte that is not UTF-8 arrives as U+FFFD, the item says `"not_utf8": true`, and the file is said on standard error;
- a finding names the file, `"file": item.contents.path`.

The document is an input of the one run like any other, so a policy over `.json` files leaves `/gragas-text.json` out. A
proof's fixtures named as what the script makes in the run (`pnpm-licences.json`, `report-<word>`, `today.json`) are
handed to the run as they are, and stand in no document.

The document lies in the system's temporary folder, which is gone when the script ends. It ends red where the patterns
name no file, and where a file is not read whole. A proof of such a policy writes the same document from its fixtures,
each a plain path without `* ? [ ] { } !`. Up to 16 it reads one by one; more, it reads the folders they lie in, 16 at
most, and gragas holds such a read to 256 files and 8 MiB a folder, 1 MiB a file. Where `conftest.toml` comes to the
plugin with no bytes, such a proof is refused. Over 8,213 files of 105 MB, all read this way, the script took 15 s on a Mac, and 2 s for one line
of 5 MB.

Two things a policy can do beyond one parsed file:

- read a file of an ending Conftest does not know, as text: a policy with `"read": "lines"` over `**/*.sql` can deny
  `CREATE EXTENSION`;
- judge several files together: one over `docs/register.md` and `**/*.go`, with `"read": "lines"`, can deny a bug id that the code names and the
  register has no row for.

TOML, HCL and Dockerfiles are not parsed: a policy reads them as text alone, with `"read": "lines"`.

One run judges every policy, over the files git tracks that any pattern names. Conftest reads each by its ending,
`.json`, `.yaml` or `.yml`, and hands all of them to every policy as one input, `[{"path": ..., "contents": ...}]`, a
document to an item. So a policy:

- picks its own files by the end of `path` after a `/`: it starts `./` in a project and with another folder in a proof,
  so "only at the root" can't be proven and run alike;
- gets one item for each document of a YAML file and for each element of a file whose top is an array. A file that is
  `[]` is not in the input at all, so a policy that needs a file denies where its `path` is missing;
- reads YAML as version 1.1: the key `on` of a workflow arrives as `"true"`, and as `"on"` where the file quotes it, so
  a policy over workflows takes both;
- puts the path and the rule into `msg`, since Conftest prints `Combined` for the file;
- gives each finding as `{"msg": ..., "file": <path>}`. Without a file of those asked, a proof did not run;
- gives `msg` as text: Conftest drops an entry of `deny` that is neither text nor an object without a word.

The capabilities file leaves out what reaches the network, the process, the clock or chance, and every function of
Conftest's own.

The limits:

- A proof holds that every policy checked something and that no exception was reported. In a project, gragas prints the
  run line and the gate that runs it sees Conftest's exit code alone.
- A folder with `today.json` or `report-<word>` proves the policy's text, not that its entry asks for the file: without
  `"today": true` or `"report"` the script hands the project's run no such file, so a policy has to deny where the file
  isn't there exactly once.
- A named file of another ending, and one that does not parse, end the run red, unless its policy reads lines. A policy whose patterns name no file,
  while another's of its kind (reading lines, or parsed) do, is said on standard error and does not end the run red.
- Conftest starts a new document only at a line that is `---` and nothing else, in the file's own line ends, and reads
  the first document alone where one is written otherwise. So the script looks at every YAML file first, and ends red,
  with file and line, at: a line starting `---` that holds anything more (unless only blank lines and comments stand
  above it); a document after a `...` line with no `---` between; mixed line ends, a CR alone or a Unicode line end; and
  UTF-16. A file all in CRLF is read whole.
- A name git quotes (a line's end, a quote, a backslash or a control character), a named submodule or link to a folder,
  an empty list and a list too long for the system each end the run red. The list is never split over several runs: a
  policy would see a part of the files.
- A rulebook with no policy builds no script, so a printed run line ends red.
- The script needs `sh`, `git`, `sed`, `awk` and `tail`; on Windows, Git's own shell has them. With a list it also
  needs `grep`, `mktemp`, `rm` and pnpm, and with a policy that reads lines `wc`, `tr`, `mktemp` and `rm`.
