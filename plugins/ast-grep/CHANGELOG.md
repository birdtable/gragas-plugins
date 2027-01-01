# Changelog of the ast-grep plugin

## 5.0.1

Since 5.0.0.

- The run lines carry `--no-ignore hidden`, so `ast-grep` reads hidden folders, `.github/` among them.
- Built on gragas-plugin-sdk at commit 3b464163.
- Added: `report` counts the file of the project's own `ast-grep scan --json` by rule and file.
- Added: `comments` lists the `ast-grep-ignore` comments of source files.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.

## 5.0.0

Since 4.0.0. A major version: the manifest is of plugin contract 4. It is the only version the folder holds.

**Changed**

- `shown.rules` is a rule file ast-grep runs: the rules at report and the values that wait, and no other rule. `gragas`
  prints the line that runs it (`wiring.run_line_shown`).
- `preset` and `merge` are gone, as operations and from the manifest. `build` writes `rules.yml` for every package,
  and `compare` reads the project's own rule files line by line. ast-grep's config takes in the built rules, so those
  files stay the project's own.
- `project.json` is read no more: a project's own rules are files below a folder its `sgconfig.yml` names.
- The plugin answers contract 4 alone.
- The manifest names the line that runs the tool, `node_modules/.bin/ast-grep scan`, so gragas asks a project for
  it in its hooks and in CI.
- `compare` looks for a rule on trial at the severity it is written at, a warning, and for a rule at info as a hint.
  Before, it called the built file's own rule missing.
- One `rules.yml` for every package: where one rule of an id cannot carry each entry, it runs wider or stricter and
  `not_done` names the rule and the folder.

## 4.0.0

Since 3.1.3. A major version: the manifest is `plugin.json` of the next contract. It is the only version the folder
holds.

**Changed**

- A project that installed the release's package reads the rules from it, and nothing is placed. A project without the
  package, or with a `project.json` of its own, has `rules.yml` placed as before.
- The manifest says which config files ast-grep reads and how its rule files are named in them, so `gragas check` can
  compare a project's rules with the rulebook's.

## 3.1.3

Update from 3.1.1.

**Changed**

- Built with SDK v0.13.0.
- A `rules.yml` whose comment line, or the comment after a `---`, holds a line end besides its own (a CR, U+0085,
  U+2028 or U+2029) is refused by plan and by merge, with the line's number. A file without such a line is taken or
  refused as before.
- A plan parses a `rules.yml` it takes once, not three times. A merge reads a preset of one JSON object to a line
  without YAML, and compares only the rules whose bytes differ. A project with many rules waits less, and what both
  answer for a file they take is the same, byte for byte.

## 3.1.1

Update from 3.1.0.

**Changed**

- Built with SDK v0.12.1: the answer for a failed run holds, beside its exit code, the first lines of the tool's
  stderr.
- A run names an `sgconfig.yml` of its own, with `ruleDirs: []`, by `--config`. Before, ast-grep took the first
  `sgconfig.yml` from the working folder upward, whose `languageGlobs` could give a file another language, or none.
- A file of a language no rule names is refused before the run, by name. ast-grep passes over it without a word, so
  the run read as clean.
- A `rules.yml` of more than 1 MiB, which reaches the plugin without its bytes and so unchecked, is refused.
- An exit of 1 with no match of severity error read is a run that did not run.

## 3.1.0

Since 3.0.0.

**Changed**

- The merge refuses a project rule that changes a rule of the preset: a rule with a preset rule's id may only repeat
  it. One that changes a member, or adds one (`kind`, `ignores`, `files`), is refused by the rule's id. 3.0.0 joined
  it over the preset's rule. A project that did this gives its rule an id of its own, and turns a preset rule off by
  gragas's exemption or rung.
