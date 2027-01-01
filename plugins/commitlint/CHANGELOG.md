# Changelog of the commitlint plugin

## 4.0.0

The first release. Plugin contract 4: `plan`, `entries`, `findings`, `build` and `compare`, which answers each config of the project's own with
an `unseen` row.

The manifest names the config files `check` compares.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
