# Changelog of the cspell plugin

## 4.0.0

Since 3.0.1.

- `compare` counts every variety of the rule's language as holding it (`en`, `en-US`, `en-GB`), and another language as
  weaker.
- A rule may list words for some files alone, as `flagWords/<name>` with `files` and `words`. A cspell comment that
  hides words from such a file is a finding, and `compare` says when the project's config takes a listed word out.
  `build` writes `gragas-reporter.mjs` beside the settings file, and the project's own run fails on such a comment.
- The reporter that `build` wrote, at its path and with its bytes below the mark line, is no config: a proof hands
  the built files back, and the plugin no longer refuses them. Any other JavaScript config stays refused.
- `build` writes the config and `compare` reads the project's own. The project's config imports the built file, and the run line names no
  `--config`.
- Built on gragas-plugin-sdk at commit 3b464163.
- What `compare` cannot judge in the project's config is "not judged".
- A changed value that `build` cannot give is named under `not_done` as `change`, so `check`
  says that the rule is not checked at that value.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
