# Changelog of the spectral plugin

## 4.0.0

Since 3.0.1.

- `build` writes the config and `compare` reads the project's own.
- The entry of a declared rule may hold `options`, written as the rule's `functionOptions`; `compare` holds the
  project's own lines to them.
- The lines of the project's `project.yaml` are merged into the built ruleset, rule by rule.
- Built on gragas-plugin-sdk at commit 3b464163.
- A ruleset in JavaScript is always "not judged".
- The ruleset is found under each name Spectral takes, with or without the leading dot.
- A rule on trial is written at `warn`, and `compare` asks a warning of it.
- A changed value that `build` cannot give is named under `not_done` as `change`, so `check`
  says that the rule is not checked at that value.

**Added**

- `report`: the results of a report of `spectral lint --format json`, counted by rule and file.
- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
