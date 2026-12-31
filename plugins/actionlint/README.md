# actionlint

The actionlint plugin of plugin contract 4, for actionlint 1.7.12. One entry for each of the 18 kinds that release
reports. The run turns shellcheck and pyflakes off, so those two entries are off.

An entry's value lists the config's ignore patterns. `runner-label` also shows the config's self-hosted runner labels,
and `expression` its `config-variables`, since each changes what that kind reports.

## The built file and the project's own

The plugin builds `actionlint.yaml`, and actionlint is run with `-config-file` on it. The project's own lines stand in
`.gragas/presets/actionlint/project.yml`, in actionlint's own form. Its `self-hosted-runner` labels and
`config-variables` go into the built file, and are no finding. Its ignore patterns do not: a pattern is over a
message of any kind, so each one is a finding against every rule that an entry holds. A runner label is a pattern:
one that matches any name, such as `*`, would silence `runner-label`, so it is not written and is a finding against
that kind's rules.

A `.github/actionlint.yaml` or `.github/actionlint.yml` is a second config, which actionlint takes by itself when it
runs without `-config-file`, the first of the two that exists. `gragas check` reports each of them the project keeps,
whatever it sets, and `compare` is not given it: move its lines to `project.yml` and delete it. This needs gragas 0.8.1
or later.

actionlint's config turns no kind off and sets no severity: a build asked for either says it is not done.

A rule on trial fails a run like any other, and is named as not done.

As a config read for its entries, the plugin takes `.github/actionlint.yaml`, `.github/actionlint.yml` or either by its
base name.

The run reads actionlint's one-line output. A line that is no problem of a file the run was given, as a message over
two lines would be, is a run that did not happen, never one line skipped.

## Setting actionlint up for gragas

The manifest's place for actionlint is `.tools/bin/actionlint` in the project. gragas starts no program below the project,
so an actionlint there is not taken, also when a `tool-paths` line names it. Install actionlint 1.7.12 in a folder of its own
outside every project:

```sh
GOBIN=/home/me/tools/actionlint go install github.com/rhysd/actionlint/cmd/actionlint@v1.7.12
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute, the project's as `pwd -P` prints it:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "actionlint@1.7.12": "/home/me/tools/actionlint/actionlint"
    }
  }
}
```

To name it for every project, write the `actionlint@1.7.12` line in the tools file instead.

A new pin of actionlint takes a look at its changelog for a kind of file it collects and `wiring.judges` does not name;
`judges_test.go` runs only the kinds it lists.
