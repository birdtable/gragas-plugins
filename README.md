<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="docs/mark/gragas-plugins-banner-dark.svg">
    <source media="(prefers-color-scheme: light)" srcset="docs/mark/gragas-plugins-banner-light.svg">
    <img src="docs/mark/gragas-plugins-banner-light.svg" width="407" alt="The gragas-plugins mark, a puzzle piece, its top tab in teal, then gragas's feather in teal to indigo and the name.">
  </picture>
</p>

The plugins that connect [gragas](https://github.com/birdtable/gragas) to each tool: `actionlint`, `agnix`, `ast-grep`, `biome`, `changie`, `commitlint`, `conftest`, `cspell`, `dependency-cruiser`, `eslint`, `gitleaks`, `go`, `golangci-lint`, `goreleaser`, `html-validate`, `jscpd`, `knip`, `lychee`, `markdownlint-cli2`, `oasdiff`, `osv-scanner`, `prettier`, `publint`, `rulebook-checks`, `shellcheck`, `spectral`, `squawk`, `stylelint`, `syncpack`, `tsc`, `vale`, `vitest` and `zizmor`.

gragas names no tool. A plugin is a WebAssembly module with a `plugin.json` manifest. It answers gragas's five operations (`plan`, `entries`, `findings`, `rank` and `preset`) for one tool, and gragas runs it with [wazero](https://wazero.io). The plugins are written with [gragas-plugin-sdk](https://github.com/birdtable/gragas-plugin-sdk); its `declarative` package covers a tool whose rules are a flat list, with no code of your own.

## Layout

A plugin is a Go module at `plugins/<name>/` whose main package builds for `wasip1`. A release of it is a bundle, `plugins/<name>/<version>/`:

    plugin.json          the manifest, with the digest of plugin.wasm
    plugin.wasm          the module, built for wasip1
    testdata/cases       a request and its response, one folder a case
    testdata/fixtures    the planted and the clean files a run reads
    testdata/recordings  made by `gragas plugin record`

`plugins/README.md` says how to rebuild a bundle and write its digest.

A new bundle's cases and recordings are written by `gate/record`, in a `plugin-record` workflow that `main` does not have. To record, push the branch that holds the bundle as `record/<plugin>`, with `.github/workflows/plugin-record.yml` added to it: the workflow runs on a push to `record/*` from that branch alone, and the branch never lands. The bundle names its calls in `testdata/record.json`, with their config files and fixtures under `testdata/record/`:

    {"tool":"<tool>","version":"1.2.3","calls":[{"op":"entries","config":["tool.toml"]},{"op":"findings","fixtures":["src/a.txt"]}]}

The tool is the one a pin names, a row of `tools.yaml`, the npm lock `tools/<tool>/package-lock.json` or `tools/<tool>.mod` with its sum. A call may name its case's number with `"case"`. It may also name one folder below `testdata/record/` with `"folder"`: that folder's files lie at the project's root for this call alone, and its `config` and `fixtures` name them from there. So two calls can give a tool two files of one name. Read the files of the run's artifact before committing them. Each call's raw output is kept in `testdata/recordings/<tool version>/call-<n>-<op>/`, and a bundle that already holds a recording is refused: remove the old ones in the branch's commit first.

A tool's npm lock is made by the same workflow. It cannot be dispatched while `main` does not have it, so the `record/` branch's copy sets `PLUGIN` to the tool's folder under `tools/`, holding its `package.json`, and `BEFORE` to an RFC 3339 time at least 7 days old. It then records nothing and uploads `package.json` with the `package-lock.json` npm resolves as of that time, running no package's script.

Five modules are no plugin, and each holds only tests. `gate/installs` holds the install of every bundle, and of every plugin's embedded adapter, to one exact release of each package it names: an npm package by its row in `plugins/installs.yaml`, past the release-age window, and a Go module by its exact tag. `gate/taskfile` holds `Taskfile.yml` to Go by go-testkit's `taskfile.Check`: a command that keeps logic in shell has its line and reason in `taskfile-exceptions.txt`. It does not read the scripts under `gate/` that a command runs. `gate/hooks` holds `hooks/` to `gate/hooks.allow` by each file's name and sha256. `task hooks` installs `origin/main`'s hooks in the clone's git folder, so a change there runs once it is on `main` and the clone is armed again, and `go-tests` on CI makes it loud. `gate/workflows` holds `.github/workflows/golden-update.yml` to what it may do: run by dispatch alone, read the repository and push nothing. `gate/wasm` builds one plugin's `plugin.wasm` under `-update` alone, by `gate/wasm-update.sh`: dispatch `golden-update` with the plugin `wasm` and the pattern `^TestTheModuleIsBuilt$/^<plugin>$`, and commit the two files it uploads.

## Develop

`task pre-push` reads what a push would publish: the secret scan and hatch's read of secrets, listed names and private text over the pushed commits. Vet and tests of every module (in the workspace and again with it off; a plugin not moved yet has no place in the workspace, see `gate/go-work.sh`), the form checks (`task forms`), `hatch oscode` for code that knows one operating system (`os-words`, `os-calls` and `os-plants`; the lists in `gate/oscode-words.txt` and `gate/oscode-calls/` only fall) and the release plants are CI's, on a pull request labelled `ci:full` and on a ready drain; `task landing` adds the staged secret scan and the names read of every tracked `plugin.wasm`, which needs the names list and so runs in no hosted job. The build of each bundle's `plugin.wasm` from its folder with the pinned Go (the build is a function of the module's tree, so anyone rebuilds it byte for byte and gets the manifest's digest), with the plugin tests run on it, and the plants that hold that check red, are CI's: the shards of the plugins member (`plugins-first` to `plugins-twenty-fifth`) and `plugins-plants` run on every pull request, and `task plugins` and `task plugins-plants` run them by hand. A `plugin.wasm` built by dispatch is trusted no further than one built anywhere: the plugins member builds it again on the pull request and compares, and `hatch leak` reads the pushed module for names. Go, the task runner and gragas are pinned in `gate/pins.conf`, hatch, gitleaks and actionlint in `tools/<tool>.mod` with its sum (`hatch oscode` has its own hatch in `tools/oscode.mod`; gitleaks's version in `gate/pins.conf` too, and the two move together), and the release programs in `tools.yaml`, so nothing is installed. `task hooks` runs them on commit and push, from a copy of `origin/main`'s hooks in the clone's git folder; run it again when `main` changes a hook. A push of a commit whose `hooks/` or hatch pin differ from `origin/main`'s is refused.

A case's answer is written by its test's `-update` flag, which no gate passes. To write a plugin's answers on Linux, dispatch `.github/workflows/golden-update.yml` with a branch of this repository (its plain name; a `refs/` name, a commit's hex name and a fork's ref are refused, and the run checks out the commit the name resolves to, which it prints), the plugin's folder name and a `-run` pattern: it runs that plugin's tests with `-update` at the branch's head and uploads each changed file and one diff of them as the run's artifact. It pushes nothing, and it names a change outside a `testdata/` folder. A change inside a bundle `RELEASES` records is held by `task ledger`, which it does not run. Read the diff, then commit the answers yourself with the cause.

## Releases

A bundle's tag is `<name>/v<version>`, annotated, on a commit of `main`, and its message carries the bundle's digest. `RELEASES` lists each release with its tag object, commit and digest, so a tag moved or made again is caught. `gate/release.sh` makes and checks them.

To release on CI, dispatch `.github/workflows/release.yml` on `main`, with the `plugin` to release: the input is required, has no default and takes the folder name of a plugin under `plugins/`, or a list of them with a comma and no space between two (`a,b`). An empty value proves and tags nothing, and a value that names no such folder is refused before any tag is made. The run releases those plugins' version folders whose tag has no `RELEASES` line and is not on origin. The second required input, `expect`, names the digest of each of those bundles as `<name>/v<version>@<64 hex>` (the hex after `sha256:` in the line `task release-plan` prints), a comma between entries. `task release-tags` (`gate/release-tags.sh`) runs `gate/release.sh plan` for each first, and makes no tag if one plan is red or if the bundles planned and the digests expected differ in any way (a wrong digest, a bundle with none, a digest for no bundle); a re-run after some tags landed leaves those out of the list. Count the digests before the dispatch, and never take them from the release run's own log: a refused run prints what it planned, and a second run given that value would only be held to its own answer. To count them on GitHub, dispatch `.github/workflows/release-plan.yml` on `main` with the same `plugin`: it runs the plans with a token that only reads, makes no tag, and shows the digest lines in the run's summary (its ref side). The release run then tags each one, annotated, with the digest line, and appends its `RELEASES` line. birdtable/ci's tag-push.yml pushes the tags together in one atomic push and opens the pull request that lands the `RELEASES` lines. After the push, `task release-verify` (`gate/release-verify.sh`) rebuilds each pushed tag from the tag origin holds with `gate/release.sh tagged`, and `task ledger` holds the ledger, with a token that only reads; a red one turns the run red and cannot undo the push.

## Contributing and security

See [CONTRIBUTING.md](CONTRIBUTING.md). Report a vulnerability as [SECURITY.md](SECURITY.md) says.

## License

Apache-2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
