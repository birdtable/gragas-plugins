# Changelog of the markdownlint-cli2 plugin

## 4.0.1

Since 4.0.0.

- Built on gragas-plugin-sdk at commit 3b464163.
- `compare` finds the config of a project that lies in a folder of the repository, such as
  `svc/.markdownlint.jsonc`, and compares it.
- A changed value that `build` cannot give is named under `not_done` as `change` or `change-folder`, so `check`
  says that the rule is not checked at that value.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.

## 4.0.0

Since 3.0.2. Plugin contract 4: `build` and `compare` take the place of `preset`. `build` writes
`shared.markdownlint.jsonc` and asks for one `extends` line in the config that wins: a `.markdownlint.*` file, else a
`.markdownlint-cli2.*` one. A config that already extends another file, or one in JavaScript, gets no line, and every
rule is named as not done. markdownlint holds one setting of a rule for every file, so what is asked for some folders
only is not done either. `compare` reads the project's config and the one file it extends. A config that has
taken the line is read for its rules together with the built file, which has to be in git: `plan` reads that file, and
`entries` lays the project's config over it. A findings run of such a config is refused by name.

The manifest's setting is `/extends`, so gragas looks for the built file in the project's config, not in a command
line.

## 3.0.2

Since 3.0.1. The plugin is named `markdownlint-cli2`, as its tool is, where it was named `markdownlint`: gragas releases
a plugin only under its tool's name. Its folder is `plugins/markdownlint-cli2`, and its release tags begin
`markdownlint-cli2/`. The module and the rest of the manifest are those of 3.0.1.

What changes for a reader: a lock or a plugin source that names the plugin `markdownlint` names `markdownlint-cli2` to
take this version. The tool is `markdownlint-cli2` as before, so a rule that binds it needs no change, and the waiver
comment and the placed file, `shared.markdownlint.jsonc`, are the same.
