# lychee

The lychee plugin is written on the SDK's `plugin` package, for the `source` and `prose` targets. **A run stays off the
network** unless a config says `offline = false`: the run adds `--offline`. An online run needs the network, and
the run is planned `isolated` also then.

lychee prints no effective config, so the plugin reads the project's TOML config itself (`lychee.toml`, or a name
that holds `lychee` and ends in `.toml`), laid over the built file when both are there. It reads keys by an
allowlist: a key is carried in the entry, or is listed in `config.go` with why it cannot weaken the check, or is
refused, and so is a key the plugin does not know. The refused ones are `preprocess`, `output`, `files_from`,
`cookie_jar`, `exclude_file`, `archive`, `suggest`, `dump`, `dump_inputs` and `generate`. A config of this tool can run a command (`preprocess`), so the manifest says
`config_loads_code`.

lychee has no id for a check, so there is one entry, `offline`, whose value is the run's mode (`true` or `false`)
and whose options are the settings that shape the check. A finding is one link that failed or timed out, keyed
`offline`. A fixture that `exclude_path` matches is not read and lychee exits 0, so such a run did not happen. A pattern the plugin
cannot compile is refused.

lychee has no inline ignore comment, so the manifest names none: an exception is an `exclude` in the
config. The plugin builds `shared.lychee.toml`, which `--config {file}` hands the tool.

lychee has one config for a whole run, so the built file holds the entry of the root, or of the first folder where the
root has none. What another folder asks otherwise, and a rule left out, warned or at report, is named as not done.
`gragas explain` and `gragas check` read the project's own `lychee.toml` for the keys a rule of the rule book binds.

A rule on trial fails a run like any other, and is named as not done.

lychee is one binary, and the manifest has no install command: see "Setting lychee up for gragas" below. lychee also reads
`.lycheeignore` by itself and checks no link it matches, so one that is not empty is refused: the config is then
unreadable and a run one that did not happen. Its lines belong in `exclude`. With `cache = true` lychee takes the
links in `.lycheecache` as answered, so that setting is refused, and so is a `.lycheecache` that is not empty. A run
that warns about a fixture, or about content that is not UTF-8, did not happen; no recording shows that warning yet. The recording is the config round
of lychee 0.24.2 over no file, in the layout `gragas plugin record` writes, with its duration set to zero.

## Setting lychee up for gragas

The manifest's place for lychee is `.tools/bin/lychee` in the project, and gragas starts no program below the project, so a
lychee there is not taken, also when a `tool-paths` line names it. Put lychee, at a version in the plugin's range
(`>=0.24.2 <0.25.0`), in a folder of your own outside every project.

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute, the project's as `pwd -P` prints it:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "lychee@0.24.2": "/home/me/tools/lychee/lychee"
    }
  }
}
```

To name it for every project, write the `lychee@0.24.2` line in the tools file instead.
Set `sandbox: netblock` in the settings file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "Which reads need the block", says more.

`report` counts the dead and timed out links of the project's own `lychee --format json` run by rule and file. A report
that is empty, cut off, of another form, of no checked link (`total` 0) or counts a failure it does not name is an
error, never a count of none. The files lychee passes over are named on stderr alone, so a report cannot tell them from
clean ones, and a link of a status lychee cannot place (`unknown`) is in neither list it counts. Start the run at the
repository's root: the report names files from the folder it was started in.

## A project's own lines

`.gragas/presets/lychee/project.toml` holds settings of lychee's, and is held to the allowlist a config is held to. Its
value wins over the rulebook's key by key, and a list it writes is the whole list of the built file. `gragas check` names
what its lines weaken: among them a `scheme`, `include` or `extensions` that covers less than the rulebook's, and a
`remap` or `fallback_extensions` with a member the rulebook's lacks, and a `base_url` or `root_dir` other than the
rulebook's.
