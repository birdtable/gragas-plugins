# jscpd

The jscpd plugin of plugin contract 3. It provides `plan`, `findings` and `preset`, for the source target.

One run reads every file it is handed, with the plugin's own config: a clone counts from 80 tokens and 10 lines.
The config is named on the command line, so a project's `.jscpd.json` or `package.json` key is not read. Each clone
is one error with the key `duplicate-code`, at its first place, and the message names the second.

`jscpd:ignore-start` and `jscpd:ignore-end` comments take a block out of the run. The plugin does not see them.

## Not proven

No run of jscpd stands behind any of this: the flags and the report are read from the 5.4.4 release's documents and
reporter source. There are no cases, no recordings and no built `plugin.wasm` yet. To be shown by a run:

- the report's `name` is the absolute path with `--absolute`;
- `--exit-code 0` gives exit 0 whether or not a clone is found, and a failed run does not;
- a named config stops jscpd from reading the project's;
- the launcher starts its platform binary under gragas's run.
