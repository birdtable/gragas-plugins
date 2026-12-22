# jscpd

The jscpd plugin is written on the SDK's `plugin` package, for the `source` target. jscpd finds copied blocks, and
it has one rule, so there is one entry, `jscpd/duplicate-code`, the id its SARIF report gives. A finding is one clone,
at its first place; the message names the second. It is an error: the entry takes no other severity and cannot be
turned off.

**Settings.** The plugin reads the project's `.jscpd.json` itself, laid over the preset when both are there, and the
run then places the merged file, since jscpd takes one `--config`. A key that shapes what counts as a clone is carried
in the entry's options (`minLines`, `minTokens`, `ignore` and the others `config.go` lists), and a key that only shapes
the report is passed over. The rest is refused: keys that hide clones or take files out of the check (`baseline`,
`changedOnly`, `pattern`, `format`, `maxLines`, `maxSize` and the like), keys that decide what fails (`threshold`,
`exitCode`), `semantic`, which sends code to a model or downloads one, and any key the plugin does not know, since jscpd
only warns about one.
The `jscpd` key of `package.json` is not read: every run names its config, so jscpd reads no other.

**The run.** Only the files gragas names are compared, so a clone of a file outside them is not found. The report is
SARIF, written to a file and collected. jscpd exits 0 with clones found, so any other exit, or no report, is a run
that did not happen. The preset op writes `shared.jscpd.json`, which `--config {file}` hands the tool; it is plain
JSON and carries no mark.

**Files jscpd does not read.** It leaves a file out without a word when it knows no format for it, when the file is
not UTF-8, is a symlink or is matched by `ignore`. So the check is followed by counting runs over the same files and
config, with `--min-tokens 0 --min-lines 0`, where jscpd counts each file it can read. Fewer counted than given is a
check that did not run, "read N of M"; it does not name the files. A file `ignore` matches is one of these: give jscpd
no file that the config leaves out. A file too short to hold a clone (`minLines`, `minTokens`) is read and clean.
An empty markdown or component file is not counted, so it too reads as not read, and so does the second
name of one file given twice under two names.

A markdown or component file (`.md`, `.markdown`, `.mkd`, `.vue`, `.svelte`, `.astro`) is counted in a run of its own,
and so is every file once `formatsExts` or `formatsNames` holds `astro`, `markdown`, `md`, `mkd`, `svelte` or
`vue` anywhere, as part of an extension or a file name too. A check holds 48 runs: the check
itself, one for all other files and one for each of these, and more are refused. The run passes `--max-size 1gb`, so
size leaves none out. `jscpd:ignore-start` and `jscpd:ignore-end` comments hide what they enclose.

**The launcher.** The `jscpd` package's script only starts a native binary from a platform package (such as
`jscpd-linux-x64-gnu`), each pinned to the same version by that `package.json`.

The recording is the config round of jscpd 5.4.3 (`--debug` over no file), in the layout `gragas plugin record` writes.
