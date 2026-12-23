# lychee

The lychee plugin is written on the SDK's `plugin` package, for the `source` and `prose` targets. **A run stays off the
network** unless a config says `offline = false`: the run adds `--offline`. An online run needs the network, and
the run is planned `isolated` also then.

lychee prints no effective config, so the plugin reads the project's TOML config itself (`lychee.toml`, or a name
that holds `lychee` and ends in `.toml`), laid over the preset when both are there. It reads keys by an
allowlist: a key is carried in the entry, or is listed in `config.go` with why it cannot weaken the check, or is
refused, and so is a key the plugin does not know. The refused ones are `preprocess`, `output`, `files_from`,
`cookie_jar`, `exclude_file`, `archive`, `suggest`, `dump`, `dump_inputs` and `generate`. A config of this tool can run a command (`preprocess`), so the manifest says
`config_loads_code`.

No config that passes writes a file: `output`, `cookie_jar` and `cache = true` are refused. A config can hide a link
from the check: by leaving it out (`exclude`, `include`, `exclude_path`, `scheme`, `skip_missing`, the `exclude_*`
address classes and the like), by taking more answers as good (`accept`, `accept_timeouts`, `insecure`), by rewriting
it (`remap`, `base_url`, `root_dir`) or by checking offline, the default. The entry shows each of these.

lychee has no id for a check, so there is one entry, `offline`, whose value is the run's mode (`true` or `false`)
and whose options are the settings that shape the check. A finding is one link that failed or timed out, keyed
`offline`. A fixture that `exclude_path` matches is not read and lychee exits 0, so such a run did not happen. A pattern the plugin
cannot compile is refused.

lychee has no inline ignore comment, so the manifest names none: an exception is an `exclude` in the
config. The preset op writes `shared.lychee.toml`, which `--config {file}` hands the tool.

lychee is one binary, which a project places at `.tools/bin/lychee`: the manifest has no install command. lychee also reads
`.lycheeignore` by itself and checks no link it matches, so one that is not empty is refused: the config is then
unreadable and a run one that did not happen. Its lines belong in `exclude`. Known limit: a `.lycheeignore` that is a
symbolic link, is not tracked or lies in another folder is not seen by gragas and so not refused, while lychee run by the
project obeys it. With `cache = true` lychee takes the
links in `.lycheecache` as answered, so that setting is refused, and so is a `.lycheecache` that is not empty. A run
that warns about a fixture, or about content that is not UTF-8, did not happen; no recording shows that warning yet. The recording is the config round
of lychee 0.24.2 over no file, in the layout `gragas plugin record` writes, with its duration set to zero.
