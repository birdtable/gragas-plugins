# jscpd

The jscpd plugin of plugin contract 4. It provides `plan`, `entries`, `findings`, `build` and `compare`, for the
source target and jscpd 5.4.

One run reads every file it is handed, since a clone is found across files of one run alone. The two thresholds,
`minTokens` and `minLines`, are the config's. `entries` tells the project's, with jscpd's own 50 and 5 where a file
names none. A config key that may narrow what jscpd looks at (`ignore`, `format`, `path`, `mode`, `maxSize` and the
like) is refused. The run names a config of its own that holds the two numbers alone, so nothing else of a file
reaches it. Each clone is one error with the key `jscpd/duplicate-code`, at its first place.

`build` writes one `jscpd.json` for the whole project, with the root's numbers. What a folder asks otherwise is named
under `not_done`, and so is what one config cannot carry. A project runs it with
`jscpd --config .gragas/presets/jscpd/jscpd.json --exit-code=1 .`, since jscpd by itself exits 0 on a clone.

A rule on trial fails a run like any other, since jscpd has no warning level, and is named under `not_done`.

`compare` reads the text of the project's own config, under either of jscpd's spellings of a key. A higher number
finds fewer clones and reads weaker, a number left out counts as jscpd's own, and every key not known to hide
nothing reads weaker. gragas hands the plugin the three files the manifest names, not the `jscpd` key of
`package.json`.

The run line is jscpd's own run, which skips a file over 1mb and what `.gitignore` names, where the plugin's run
reads both.

`jscpd:ignore-start` and `jscpd:ignore-end` comments take a block out of the run. The plugin does not see them.

## Not proven

jscpd 5.4.4 has shown, run by hand, that the report names absolute paths, that `--exit-code 0` exits 0 on a clone,
and that a named config shuts out the project's. The recordings, made by gragas on a hosted Linux runner, show that
its launcher starts its platform binary under gragas's run, that a clone of two files is reported and that the run
exits 0. No run on another system stands behind it.

A file whose ending jscpd does not know is not read, and the run is clean all the same: a finding can come only from
a file it reads.

A project's own lines are not taken yet: with `.gragas/presets/jscpd/project.json` there, the build is refused.
