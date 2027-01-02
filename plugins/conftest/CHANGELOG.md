# Changelog of the Conftest plugin

## 5.0.0

Since 4.0.1.

- The plugin has `build` and `compare`: a rulebook can carry Rego policies. `build` writes them to
  `.gragas/presets/conftest`, and one run, which the run line starts with the built `run.sh`, judges by
  all of them the JSON and YAML files their entries name, of those git tracks.
- A policy's options may ask for `"list": "pnpm-licences"`: the script then hands the run pnpm's list of the
  licences of the installed packages.
- A policy's options may ask for `"report"`, one of `agnix`, `dependency-cruiser`,
  `go`, `lychee`, `node`, `playwright` and `vitest`, and for
  `"today": true`: the script then hands the run that test or link report, refused where it is absent, in git or older
  than the code, and the day in UTC.
- A policy's options may hold `"read": "lines"`: it judges the whole text of its files, of any ending.
- An example of a pair may be a folder of files, so a policy that reads a list beside `today.json`, or a report beside
  another file, has its examples. The manifest says `pair_trees`, which needs gragas 0.3.0 or later.
- With no rule on, `build` answers the shown file, `shown.json`, alone.

## 4.0.1

Since 4.0.0.

- The run places no policy file: Conftest takes the policy files from the folder the plan read them in.

## 4.0.0

Since 3.0.4.

- The manifest names `conftest.toml` as the tool's config file, and says the plugin reads the project's files.

## 3.0.4

Update from 3.0.3. The manifest file is `plugin.json`. Nothing else changes.

## 3.0.3

Update from 3.0.1.

- Refuses every key of `conftest.toml` it does not serve, a namespace that is a pattern, and a policy or an answer with
  exceptions; the README says which.
