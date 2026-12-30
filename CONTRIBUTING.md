# Contributing

Thanks for helping. Open an issue first for anything larger than a small fix, so the change fits the plugin contract before you write it.

- Pull requests go to `main`. Keep one change to a pull request.
- `task hooks` arms the git hooks once per clone, from a copy of `origin/main`'s hooks. A push runs `task pre-push`, which reads the pushed commits for secrets, listed names and private text and nothing else, so it takes seconds; a push of `red/` branches alone runs `task pre-push-red`, which is the same. Vet, the tests and the form checks run on CI: label your pull request `ci:full`. `task go-tests`, `task forms`, `task plugins` and `task plugins-plants` run them by hand. Go, the task runner and gragas are pinned in `gate/pins.conf`, hatch, gitleaks and actionlint in `tools/<tool>.mod` with its sum (gitleaks's version in `gate/pins.conf` too, and the two move together), and the release programs in `tools.yaml`; nothing is installed.
- The secret scan reads its allowlist, `gate/leaks-plugins.toml`, as `main` holds it, so a new row does not cover the push that adds it. A change to that file cannot pass the checks today, so it waits for the gate's owners: open an issue that says which row you need and why, and don't edit the file yourself. Never add a `.gitleaks.toml` or a `.gitleaksignore`: the scan refuses both.
- A change to `hooks/` needs a maintainer's review, and `gate/hooks.allow`, the allowlist of its files by name and sha256, changes in the same pull request: `go-tests` is red on a hook the list does not hold as it is.
- The last pull request before a release goes up on a branch named `drain-...`, made from the head of `main`. Nothing lands between it and the release. The release takes only a tree that such a run, or the nightly run, has proved.
- A released bundle (`plugins/<name>/<version>/`) is never edited. A change to a plugin is a new version, with its own folder, manifest and digest; [plugins/README.md](plugins/README.md) says how to rebuild one.
- The contract itself lives in [gragas-plugin-sdk](https://github.com/birdtable/gragas-plugin-sdk) and [gragas](https://github.com/birdtable/gragas); a change to it is made there first.
- Add a test with the change, and a case under `testdata/cases` where it changes what a plugin answers.

Report a security problem as [SECURITY.md](SECURITY.md) says, never in a public issue.
