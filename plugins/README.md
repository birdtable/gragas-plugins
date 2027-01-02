# plugins

The plugins of plugin contract 2. Each is a Go module (`plugins/<tool>`); a bundle is `plugins/<tool>/<version>/`:

    plugin.yaml          the manifest, with the digest of plugin.wasm
    plugin.wasm          the module, built for wasip1
    testdata/cases       a request and its response, one folder a case (replayed by the module's tests)
    testdata/fixtures    the planted and the clean files a run reads
    testdata/recordings  made by `gragas plugin record`

Rebuild the module, then write its digest into `plugin.yaml` (`TestManifestDigest` refuses a stale one):

    GOWORK=off CGO_ENABLED=0 GOOS=wasip1 GOARCH=wasm go -C plugins/<tool> build -trimpath -buildvcs=false -ldflags="-buildid= -s -w" -o <version>/plugin.wasm .
    shasum -a 256 plugins/<tool>/<version>/plugin.wasm

The digests in the manifests come from go1.27.5, the pin of `gate/pins.conf`; a build under another Go gives another digest.
Build with the pin (`GOTOOLCHAIN=go1.27.5`).

Every module requires the SDK at v0.8.0, the first with contract 2, and the module version is in the wasm's bytes:
a bundle is rebuilt, and its digest rewritten, whenever its SDK pin moves. A contract 1 bundle is not kept.

Each plugin folder holds its own `README.md`, which says what is particular to that plugin; this page says what holds
for all of them. A plugin is found by its folder: `gate/workflows` holds the lists of modules (`test.yml`, `nightly.yml` and `go.work`)
to every `plugins/<tool>` that holds a `go.mod` (`go.work` leaves out a plugin not moved yet, `gate/go-work.sh`), and names a folder a list lacks; the installs test takes each version
folder with a `plugin.yaml`; and `TestEveryPluginHasOneReadme` refuses a plugin folder with no `README.md`.

## Two fields named `config_loads_code`

The manifest has one and some `adapter.yaml` files have one, and neither stands for the other. The manifest's says
whether a config the plugin hands to its tool can load code at all, and gragas sets by it the level that config is read
at; left out, it reads as true. A manifest's `resolve_from` raises that level to sandboxed whatever
`config_loads_code` says, since the folder it names holds code the tool loads; on a machine without a sandbox such a
read is refused. The adapter's is about linters alone: whether the tool loads linters its config names,
so whether a JSON or YAML config is checked for a custom one before the tool reads it.

## What each plugin answers

Each manifest answers how its tool is wired in, and `answers_test.go` of each plugin holds the answer by name.

| plugin | extends | answer |
| --- | --- | --- |
| eslint | yes | `extends` the package's `presets/eslint/eslint.config.js`; the installed build is read from `package.json` |
| tsc | yes | `"extends": "<package>/presets/tsc/tsconfig.json"`; the installed build is read from `package.json` |
| golangci-lint | no | places `golangci.yml`; the setting is `golangci-lint run --config <the placed file>` |
| syncpack | no | places `syncpackrc.json`; the setting is `syncpack lint --config <the placed file>` |
| knip | no | places `knip.json`; the setting is `knip --config <the placed file>` |
| biome | no | places `run.mjs` and `rules.json`; the setting is `--config-path <the placed file>` |
| jscpd | no | places `jscpd.json`; the setting is `jscpd --config <the placed file>` |
| ast-grep | no | the install line and the suppression comment only (see below) |
| gitleaks | yes | places `gitleaks.toml`; `[extend] path` in `.gitleaks.toml` |
| markdownlint-cli2 | no | places `shared.markdownlint.jsonc`; the setting is `--config <the placed file>`; a project's config may name it by `extends` |
| cspell | yes | places `shared.cspell.jsonc`; `"import": ["./<the placed file>"]` in the cspell config |
| lychee | no | places `shared.lychee.toml`; the setting is `--config <the placed file>`; no install command and no suppression comment |
| vale | no | places `shared.vale.ini`; the setting is `--config <the placed file>`; no install command and no suppression comment |
| agnix | no | places `shared.agnix.toml`; the setting is `--config <the placed file>`; the suppression comment is `agnix-disable-next-line`; no install command |
| prettier | no | the install line only; a `prettier-ignore` comment is a finding |
| spectral | no | places `spectral.yaml`; the setting is `--ruleset <the placed file>` |
| vitest | no | writes a reference file Vitest does not read; the project's config is read as text, running nothing; no run is judged |
| goreleaser | no | writes a reference file GoReleaser does not read; the project's own config is compared; no run is judged |
| changie | no | writes a reference file changie does not read; the project's own config is compared; no run is judged |
| squawk | no | places `squawk.toml`; the setting is `--config <the placed file>` |
| oasdiff | no | places `oasdiff-severity-levels.txt`; the setting is `--severity-levels <the placed file>` |
| html-validate | yes | `"extends": ["<the placed .htmlvalidate.mjs>"]` in the html-validate config |
| stylelint | yes | `"extends": ["<the placed stylelint.config.mjs>"]` in the Stylelint config |
| rulebook-checks | no | places `checks.json`; the setting is `--config <the placed file>`; no install command and no suppression comment |

The npm locator is the manifest's `locate` (`package.json`, `/name`, `/version`), which gragas reads: the one place the
npm knowledge lives, so a plugin holds no code for it.

Not answered under contract 2, recorded for contract 3: ast-grep's `ruleDirs` line is one choice by the project's files
(a package manifest, or none), and contract 2 holds one wiring per manifest.
