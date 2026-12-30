# zizmor

The zizmor plugin of plugin contract 4, for zizmor 1.32.0. One entry for each of the 41 audits of that release; an entry's
value lists the ignores the config holds for it, and the audit's own `config` where the config sets one. The run is
offline and fails on a file it cannot parse, so that such a file never reads as clean. It reports what zizmor's default
persona reports, and of the stricter `pedantic` persona the findings of `excessive-permissions` alone: zizmor ranks a
wide permissions block, or a missing one, of a workflow with one job, or of one only called, below its default persona.
A workflow with no permissions block can so have two findings, one at its first line and one at its job.

An audit that cannot report in that run has its entry off: `impostor-commit`, `known-vulnerable-actions`,
`ref-confusion` and `stale-action-refs` need the network, and `anonymous-definition`, `concurrency-limits`,
`secrets-outside-env`, `self-hosted-runner` and `undocumented-permissions` report only to a stricter persona.
`forbidden-uses` is on only when its config sets `allow` or `deny`. Parts of `artipacked`, `insecure-commands`,
`misfeature`, `obfuscation`, `ref-version-mismatch`, `superfluous-actions`, `template-injection` and `unpinned-images`
also need a stricter persona, so a run here does not report them.

`unpinned-uses` does not look at a step that uses `docker://image:tag`. `unpinned-images` does, to the `pedantic` persona
alone, so a run here does not report it.

Known gap: zizmor honours a `# zizmor: ignore[<audit>]` comment in a workflow, and this bundle does not list it in an
entry's value, so a finding waived that way is waived without being shown.

zizmor's report holds the pedantic findings the run drops, so a project with many workflows reaches gragas's output
cap sooner; a report that was cut short is a run that did not run, never a clean one.

## The built file and the list of paths

The run line uses zizmor's default persona, so the `pedantic` findings of `excessive-permissions` show in the plugin's
run and not on that line.

`build` writes `zizmor.yml` from the entries: an entry off disables its audit, a warning or an info remaps the
severity, and a rule on trial or set to warn is a warning. `unpinned-uses` has one option, `any-ref`: the paths a
workflow may use at any ref, each `owner/repository/path` to one workflow or action. The plugin writes the policies and
always ends them with `"*": hash-pin`. An owner alone, a repository alone, a wildcard, a ref, an empty line and a path
listed twice are refused. No list, or an empty one, is the strict form. `entries` reads the list back in byte order.

The project's own file, `project.yml`, is merged over what the entries say. zizmor reads one
config for the whole repository, so an audit stays on while one folder has it on, and what a project leaves out of one
folder alone is named as not done.

`compare` reads the project's own file against the entries. An audit of theirs that the file switches off, ignores a
place for, ranks lower or lets more through by ref is weaker. A `config` of such an audit that the plugin cannot judge
is not read. The run names the built file, so it reads no other.

Run without `--config`, zizmor takes one file of the project's own, the first of `.github/zizmor.yml`,
`.github/zizmor.yaml`, `zizmor.yml` and `zizmor.yaml`. `gragas check` reports each of them the project keeps, whatever
it sets, and `compare` is not given it: move its lines to `project.yml` and delete it. This needs gragas 0.8.1 or
later.

## Setting zizmor up for gragas

The manifest names no install command, and its place for zizmor is `.tools/bin/zizmor` in the project. gragas starts no
program below the project, so a zizmor there is not taken, also when a `tool-paths` line names it. Install zizmor 1.32.0
in a folder of its own outside every project:

```sh
cargo install --locked --version 1.32.0 --root /home/me/tools/zizmor zizmor
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute, the project's as `pwd -P` prints it:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "zizmor@1.32.0": "/home/me/tools/zizmor/bin/zizmor"
    }
  }
}
```

To name it for every project, write the `zizmor@1.32.0` line in the tools file instead.

A new pin of zizmor takes a look at its changelog for a kind of file it collects and `wiring.judges` does not name;
`judges_test.go` runs only the kinds it lists.
