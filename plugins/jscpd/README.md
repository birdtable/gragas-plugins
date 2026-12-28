# jscpd

The jscpd plugin of plugin contract 3. It provides `plan`, `entries`, `findings` and `preset`, for the source
target.

One run reads every file it is handed. The two thresholds, `minTokens` and `minLines`, are the config's: the
preset writes them from the rule book's options, and `entries` tells the project's, with jscpd's own 50 and 5
where a file names none. A config key that may narrow what jscpd looks at (`ignore`, `format`, `path`, `mode`,
`maxSize` and the like) is refused. The run names a config of its own that holds the two numbers alone, so
nothing else of a file reaches it. Each clone is one error with the key `jscpd/duplicate-code`, at its first place.

`jscpd:ignore-start` and `jscpd:ignore-end` comments take a block out of the run. The plugin does not see them.

## Not proven

No run of jscpd stands behind any of this: the flags and the report are read from the 5.4.4 release's documents and
reporter source. There are no cases, no recordings and no built `plugin.wasm` yet. To be shown by a run:

- the report's `name` is the absolute path with `--absolute`;
- `--exit-code 0` gives exit 0 whether or not a clone is found, and a failed run does not;
- a named config stops jscpd from reading the project's;
- the launcher starts its platform binary under gragas's run.
