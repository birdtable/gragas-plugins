# plugins

The plugins of plugin contract 2. Each is a Go module (`plugins/<tool>`); a bundle is `plugins/<tool>/<version>/`:

    plugin.yaml          the manifest, with the digest of plugin.wasm
    plugin.wasm          the module, built for wasip1
    testdata/cases       a request and its response, one folder a case (replayed by the module's tests)
    testdata/fixtures    the planted and the clean files a run reads
    testdata/recordings  made by `gragas plugin record`

Rebuild the module, then write its digest into `plugin.yaml` (`TestManifestDigest` refuses a stale one):

    GOWORK=off CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go -C plugins/<tool> build -trimpath -buildvcs=false -ldflags=-buildid= -o <version>/plugin.wasm .
    shasum -a 256 plugins/<tool>/<version>/plugin.wasm

The digests in the manifests come from go1.27.5, the pin of `gate/pins.conf`; a build under another Go gives another digest.
Build with the pin (`GOTOOLCHAIN=go1.27.5`).

Every module requires the SDK at v0.8.0, the first with contract 2, and the module version is in the wasm's bytes:
a bundle is rebuilt, and its digest rewritten, whenever its SDK pin moves. A contract 1 bundle is not kept.

The ESLint plugin wraps the SDK's plan: the config round runs `--print-config` on the plugin's own `probe.js` at the
sandboxed level, since an ESLint config is code.

The Conftest plugin does not use `declarative`: its config is `conftest.toml` and its entries are the
`deny`, `violation` and `warn` rules of the Rego files that config names, which an adapter's data cannot say. It is
written on the SDK's `plugin` package (`plugins/conftest`): the config round reads the policy folders, the run places
their files, and the findings come from `conftest test --output json`. Its keys are read in lower case, as
Conftest reads them. The run names `conftest.toml` with `--config-file` when the project has one, and with none it
refuses a `conftest.<ext>` at the root that Conftest would find for itself. Its recordings are made against Conftest 0.71.1
(`gragas plugin record`, with the policy file brought in as a config file, so a recording's policy sits at the root).

The dependency-cruiser plugin wraps the SDK's plan as the ESLint plugin does: its config may be a JS module, so the
config round cruises the plugin's own empty `probe.js` at the isolated level, and the entries are the forbidden rules of
the rule set the JSON report says it used (`/summary/ruleSetUsed/forbidden`), keyed by name, with a rule's `to` as the
value and its `from` as the options. The plan refuses a config that extends, imports or requires a file by a relative
or absolute path, since it places only the config; an extends of a package is the tool's to resolve. The SDK's list
placement writes bare names, and `forbidden` is a list of mappings, so the plugin writes each rule whole (`name`, `severity`,
`from`, `to`) in place of its name, keeping the declarative preset's choice of entries and its notes. The preset refuses
a rule with no `from` or no `to`, which dependency-cruiser does not load. Its cases are made against dependency-cruiser
18.9.0, with the scratch folder written `/s`; case 1-entries is the tool's run over the file case 11-preset writes, the
read-back of check C23.

The gitleaks plugin is written on the SDK's `plugin` package too (`plugins/gitleaks`), for the `source` target. Its
config is the project's one TOML file, read in lower case as gitleaks reads it. The plugin refuses an `[extend]` that
names a path or a url, a rule with no id, and an ignore file, as config or as fixture. With no config, the plan places
one that extends the defaults, so the run always names its config. Its entries are keyed by gitleaks's rule id: the
config's own `[[rules]]` and, with `useDefault`, the default rules of the release, less those in `disabledRules`. The
list of default ids, `default-rules.txt`, is written by `TestDefaultRules -update` from the `config/gitleaks.toml` that
gitleaks 8.30.1 compiles in, and the test reds when the file's digest or its rules change; so the bundle takes 8.30.1
alone, since a patch release may add a default rule. The run is `gitleaks dir --redact` with a JSON report on stdout.
A finding takes its rule's description as its message, and the plugin never reads the text a rule matched. A
reported path is compared with the scratch folder with both read in slashes, as gitleaks reports with slashes on
Windows too. A leak in the config is not a finding; a leak anywhere else that is not a fixture makes the run one that
did not run, never a clean one. The planted cases use rules the cases' own config defines, so no tracked file holds a
secret's shape, and no path holds the name the secret scan exempts. Its recording is the config round of gitleaks 8.30.1, run with the plan's argv over
the null device, in the layout `gragas plugin record` writes.

The ast-grep plugin (`plugins/ast-grep`) is the SDK's declarative one over one file of YAML documents. Its rules are
`rules.yml`, a rule to a document opened by `---`, written by the preset in the order of the keys and read back the same
way, and its run is `ast-grep scan --rule rules.yml`, so the project needs no `sgconfig.yml` and no rules folder. The
pinned ast-grep reads every document of such a file (`multidoc_test.go` runs the real tool over one). Its recording is a
run of ast-grep 0.51.0 over the rules of case 2-findings, in the layout `gragas plugin record` writes.

The go vet plugin (`plugins/go-vet`) is written on the SDK's `plugin` package, for the Go analyzers that run as their own
tool. Its tool is `go` (1.24 or later, for `go get -tool` and `go tool -n`), and it answers:

- **Install:** `go get -tool {source}@v{version}`, the module and release the project pins; `go get` raises the
  consumer's `go` line to the module's, which the manifest cannot say in words (contract 3). The gate holds the form
  of this line only: the module and version come from the consuming project's pin, so the installs table's release
  window does not reach them.
- **Where the installed build is:** the one `tool` line of the project's `tools/go.mod`, hashed in `tools/go.sum`. The
  plan reads both files, places them, and asks `go tool -modfile=tools/go.mod -n <name>` for the build's path. A go.mod
  with no tool line or with several is refused, since the plugin runs one build.
- **The run:** `go vet -json -vettool=<that path> ./...` over the fixtures. A finding is one diagnostic, an error keyed
  by its analyzer, at its file, line and column. go vet exits 0 with `-json`, so any other exit is a run that did not
  run, never a clean one.
- **Delivery:** nothing to place and nothing to extend (the analyzers are code, not a config), so the manifest has no
  `place`, `setting` or `preset`, and the plugin provides plan and findings alone.
- **Suppression:** go vet has no comment that silences a diagnostic, so the manifest has no `waive` and `gragas waive`
  prints none.

`TestInstallAnswer`, `TestNothingToPlaceNothingToExtend`, `TestNoSuppressionComment` and the plan and findings tests of
`answers_test.go` hold each answer. `cases_test.go -update` writes `2.0.0/testdata/cases`.

## What each plugin answers

Each manifest answers how its tool is wired in, and `answers_test.go` of each plugin holds the answer by name.

| plugin | extends | answer |
| --- | --- | --- |
| eslint | yes | `extends` the package's `presets/eslint/eslint.config.js`; the installed build is read from `package.json` |
| tsc | yes | `"extends": "<package>/presets/tsc/tsconfig.json"`; the installed build is read from `package.json` |
| golangci-lint | no | places `golangci.yml`; the setting is `golangci-lint run --config <the placed file>` |
| ast-grep | no | the install line and the suppression comment only (see below) |
| gitleaks | no | the install line and the suppression comment only (see below) |
| go-vet | no | `go get -tool`, nothing to place or extend, no suppression comment (see the go vet paragraph above); the installed build is read from `tools/go.mod` and `tools/go.sum` |

The npm locator is the manifest's `locate` (`package.json`, `/name`, `/version`), which gragas reads: the one place the
npm knowledge lives, so a plugin holds no code for it.

Not answered under contract 2, recorded for contract 3: ast-grep's `ruleDirs` line is one choice by the project's files
(a package manifest, or none), and contract 2 holds one wiring per manifest. gitleaks can extend (`[extend] path` works
in 8.30.1), but a relative path resolves against the working directory, not the config's folder, so no answer can name
one; it stays `extends: false`.
