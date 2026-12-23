# actionlint

The actionlint plugin of plugin contract 3, for actionlint 1.7.12. One entry for each of the 18 kinds that release
reports. The run turns shellcheck and pyflakes off, so those two entries are off.

An entry's value lists the config's ignore patterns. `runner-label` also shows the config's self-hosted runner labels,
and `expression` its `config-variables`, since each changes what that kind reports.

The config is `.github/actionlint.yaml` or `.github/actionlint.yml`. gragas hands it to the plugin by its base name, so
`actionlint.yaml` and `actionlint.yml` are read as it too, and the run names the file wherever it lies.

The run reads actionlint's one-line output. A line that is no problem of a file the run was given, as a message over
two lines would be, is a run that did not happen, never one line skipped.

## Setting actionlint up for gragas

The manifest's place for actionlint is `.tools/bin/actionlint` in the project. gragas starts no program below the project,
so an actionlint there is not taken, also when a `tool-paths` line names it. Install actionlint 1.7.12 in a folder of its own
outside every project:

```sh
GOBIN=/home/me/tools/actionlint go install github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.yaml`). Both paths are absolute, the project's as `pwd -P` prints it:

```yaml
version: 1
tool-paths:
  "/home/me/src/shop":
    "actionlint@1.7.12": "/home/me/tools/actionlint/actionlint"
```

To name it for every project, write the `actionlint@1.7.12` line in the tools file instead.
