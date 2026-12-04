# Contributing

Thanks for helping. Open an issue first for anything larger than a small fix, so the change fits the plugin contract before you write it.

- Pull requests go to `main`. Keep one change to a pull request.
- `task hooks` arms the hooks once per clone; the pre-push hook runs `task pre-push`, the secret scan. CI runs vet, the tests and `task ci`, which holds the check that each bundle's `plugin.wasm` rebuilds to its manifest's digest; read your pull request's run, and run `task ci` yourself only when you want it before CI. Go and every tool the checks use are pinned in `gate/pins.conf`; nothing is installed.
- A change to `hooks/` needs the gate lead's ruling, and `gate/hooks.allow`, the allowlist of its files by name and sha256, changes in the same pull request: `go-tests` is red on a hook the list does not hold as it is.
- A released bundle (`plugins/<name>/<version>/`) is never edited. A change to a plugin is a new version, with its own folder, manifest and digest; [plugins/README.md](plugins/README.md) says how to rebuild one.
- The contract itself lives in [gragas-plugin-sdk](https://github.com/birdtable/gragas-plugin-sdk) and [gragas](https://github.com/birdtable/gragas); a change to it is made there first.
- Add a test with the change, and a case under `testdata/cases` where it changes what a plugin answers.

Report a security problem as [SECURITY.md](SECURITY.md) says, never in a public issue.
