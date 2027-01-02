# knip

The knip plugin, for knip 6.44.1 up to 7. knip cannot extend a config, so the plugin places `knip.json` and
`run.mjs` in `.gragas/presets/knip`. The setting is `--config <the placed knip.json>`, and the run line is
`node .gragas/presets/knip/run.mjs --config .gragas/presets/knip/knip.json`: the script takes those words and no other.

## What a release of knip holds

- The issue type `subpaths` is in knip from 6.45.0. Below it the built file does not name the type, `build` lists each
  rule that asks for it as not done, `compare` lists it as missing, and the entry is off.
- `--no-suppressions` is in knip from 6.55.0. Below it knip has no suppressions file, and the runs do not say the flag.

## The production run

A project asks for knip's production run with one line in `project.json`:

```json
{ "production": true }
```

The run then starts knip twice: as always, and with `--production --strict`, and `--no-suppressions` from 6.55.0. Both are started and
printed whatever the first gives, and the run is green only where both end with 0.

Production mode reads the `entry` and `project` patterns that end in `!`. Where the root or a workspace writes `entry`
or `project`, each of the two needs such a pattern, or the build is refused. What is not written has knip's own
patterns, which are marked.

What keeps something out of the second run: an export tagged `@internal`, and a pattern without `!`. Production mode
does not report `devDependencies`. The usual run still reads a suppressions file, and the second one does not. Taking
the line out again only takes the second run away, and `check` does not show it.

## The built file

The built file always has `"ignoreIssues": {".gragas/presets/**": ["files"]}`: knip does not report a file there as
unused, so the scripts that gragas places are not findings. Every other issue type is still reported there. The config
may hold that value and no other, and `project.json` too.

The built file is strict JSON with no mark comment. A project adds its own settings in `project.json` beside it, which
is merged in (objects key by key, the project winning, a list the project writes its own whole) and held to the same
allowlist as a config. The check shows the project's own `entry`, `project`, `paths` and `workspaces`, which say which
files knip reads and are not judged. It compares the project's own `rules`, `include` and `exclude` with what the
rulebook asks: a type turned off or lowered is a finding, named with its line, and so is a bound type the built file
does not report.

The built file sets every type knip reports by default and the rulebook does not bind to `off`, so no other type is
reported. `devDependencies` and `optionalPeerDependencies` turn off with `dependencies` in knip, so `dependencies` is on
where one of them is.

knip has one set of rules for a whole run. An issue type on for one folder is on everywhere, and what a folder asks to
be left out, lowered or narrowed to some files is listed as not done. knip gives an issue type no value, so a changed
value is listed as not done too.

A rule on trial is written at `warn`. Beside an enforced rule of the same issue type the type stays an error, and the
trial rule is named as not done.

An entry is one of knip's issue types, ranked `error` or `warn` by knip's `rules`. `nsExports`, `nsTypes` and `cycles`
are off unless `include` names them.

The config is read as JSON, from `knip.json` or `.knip.json`, and by an allowlist: `$schema`, `rules`, `include`,
`exclude`, `entry`, `project`, `paths`, `includeEntryExports`, `includeSubpathExports`, `treatConfigHintsAsErrors`,
`treatTagHintsAsErrors` and `workspaces` (each with the layout and `include*` keys). Any other key is refused by name:
every `ignore` key, `tags`, `cycles`, a knip plugin's key, and any key a later knip adds. `entry`, `project` and `paths`
are taken as the project's layout, held inside the project, and a `project` pattern that starts with `!` is refused. A
config in code is refused. knip loads the config files of the tools a package uses, which are code, so the manifest
declares `config_loads_code` and every run is isolated.

gragas places `knip.json` in `.gragas/presets/knip`, and a read of it is not given the project's `package.json`. knip
merges a `knip` member of that file under the config, so an `ignore` or `exclude` there silences findings while gragas
still shows the rule on. Keep no `knip` member in `package.json`. Only for a config that lies beside `package.json` is
such a member refused: that file is read for the config, and each run's own is collected. That read sees the tracked
file only, so an untracked `package.json` and its `knip` member are not seen there.

An `entry` pattern that names every file is refused; `src/**`,
`**/*.*` or a narrow `project` still leaves `files` and `exports` with nothing to report. So each entry says in its
`options`, under `narrowed_by`, the config's `entry`, `project`, `paths` and `workspaces` as written. Every run takes
`--no-gitignore`, so a `.gitignore` above the run cannot take files out of it, and a `.gitignore` fixture is refused.

A run is `knip --reporter json`. Exit 0 and 1 carry the report; anything else is a run that did not happen. So is
exit 1 with a report that lists no issue, a report that lists suppressed issues, or an issue at a file that is neither a fixture nor one the plan placed. A fixture
named `.knip-suppressions.json` is refused.

The report names the files with issues, not the files knip read. A fixture with no issue that knip does not read by
itself (anything but JavaScript, TypeScript and `package.json`, or a file under `node_modules` or `.yarn`) makes the run
one that did not happen, also where a compiler in the project would have read it. A source fixture that `project` leaves
out cannot be told from a clean one; each entry's `narrowed_by` shows the `project` it was run with.

`report` counts the issues of the project's own `knip --reporter json` run by rule and file. A report that is empty,
cut off, of another form or lists suppressed issues is an error, never a count of none. A report without findings cannot
show which files were read. Start the run at the repository's root: the report names files from the folder it was started
in.

knip reads tags in the source, such as `@public` on an export, which takes it out of the report: gragas does not see
such a tag as a waiver.

## Setting knip up for gragas

gragas starts no program below the project, so the knip in the project's own `node_modules` is not taken, also when a
`tool-paths` line names it. Install knip in a folder of its own outside every project, at a version in the plugin's
range (`>=6.44.1 <7.0.0`):

```sh
npm install --prefix /home/me/tools/knip knip@6.56.0
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute, the project's as `pwd -P` prints it:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "knip@6.56.0": "/home/me/tools/knip/node_modules/.bin/knip"
    }
  }
}
```

To name it for every project, write the `knip@6.56.0` line in the tools file instead.
The project's own `node_modules` stays: it is the folder the manifest names for what the config and the code import.
Set `sandbox: netblock` in the settings file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
