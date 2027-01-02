# Changelog of the jscpd plugin

## 4.0.0

The first version. `plan`, `entries` and `findings` run jscpd 5.4 over the files at once, `build` writes `jscpd.json`,
and `compare` holds the project's own config to the same two numbers.
- A rule on trial is named as not done: jscpd has no warning level, so it fails a run.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
- With no rule on, `build` answers the shown file, `shown.json`, alone.
