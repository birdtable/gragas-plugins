# Changelog of the Prettier plugin

## 4.0.0

Since 3.0.1.

- The manifest names the files Prettier takes for its config.
- A `package.json` or `package.yaml` with no `prettier` key is no config, and stands beside one.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
