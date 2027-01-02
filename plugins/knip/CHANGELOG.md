# Changelog of the knip plugin

## 4.0.0

Since 3.0.1. It is the only version the folder holds.

**Changed**

- The built file has `"ignoreIssues": {".gragas/presets/**": ["files"]}`, so knip does not report a script that gragas
  places as an unused file.
- `build` also writes `run.mjs`, and the run line is `node .gragas/presets/knip/run.mjs --config
  .gragas/presets/knip/knip.json`. CI runs this line, and no other counts.
- A project can ask for knip's production run beside the usual one, with `"production": true` in `project.json`.
- `build` writes
  `.gragas/presets/knip/knip.json` from the entries, with the project's `project.json` in it, and `compare` reads the
  project's own `rules`, `include` and `exclude` against what the rulebook asks.
- `compare` shows the project's `entry`, `project`, `paths` and `workspaces`, which say which files knip reads, and
  does not judge them.
- knip has one set of rules for a whole run, so what differs by folder is listed as not done, and so is a changed value.
- The tool's floor is knip 6.44.1. What a release below 6.55.0 does not know, the plugin does not give it: the issue
  type `subpaths` below 6.45.0, and the flag `--no-suppressions` below 6.55.0.
- Built on gragas-plugin-sdk at commit 3b464163.
- A rule on trial is written at `warn`, and a warning that an error of the same issue type overrides is named.

**Added**

- `report`: the issues of a report of `knip --reporter json`, counted by rule and file.
- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
