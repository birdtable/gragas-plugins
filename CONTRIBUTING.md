# Contributing

Thanks for helping. Open an issue first for anything larger than a small fix, so the change fits the plugin contract before you write it.

- Pull requests go to `main`. Keep one change to a pull request.
- Run `task pre-push` before you push. It runs vet, the tests and the secret scan. The check that each bundle's `plugin.wasm` rebuilds to its manifest's digest and passes the plugin test, and its plants, are left to CI (`task plugins` and `task plugins-plants` run them by hand). `task hooks` arms it as a git hook once per clone. A push whose every ref is a branch under `red/` runs `task pre-push-red` instead, which leaves out the two Go test members only: such a branch carries a planted break, and CI shows it red on Linux. Go and every tool the checks use are pinned in `gate/pins.conf`; nothing is installed.
- The secret scan reads its allowlist, `gate/leaks-plugins.toml`, as `main` holds it, so a new row does not cover the push that adds it. A change to that file cannot pass the checks today, so it waits for the gate's owners: open an issue that says which row you need and why, and don't edit the file yourself. Never add a `.gitleaks.toml` or a `.gitleaksignore`: the scan refuses both.
- A change to `hooks/` needs a maintainer's review, and `gate/hooks.allow`, the allowlist of its files by name and sha256, changes in the same pull request: `go-tests` is red on a hook the list does not hold as it is.
- A released bundle (`plugins/<name>/<version>/`) is never edited. A change to a plugin is a new version, with its own folder, manifest and digest; [plugins/README.md](plugins/README.md) says how to rebuild one.
- The contract itself lives in [gragas-plugin-sdk](https://github.com/birdtable/gragas-plugin-sdk) and [gragas](https://github.com/birdtable/gragas); a change to it is made there first.
- Add a test with the change, and a case under `testdata/cases` where it changes what a plugin answers.

Report a security problem as [SECURITY.md](SECURITY.md) says, never in a public issue.
