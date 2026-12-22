# Changelog of the ast-grep plugin

## 3.1.1

Since 3.1.0.

**Changed**

- A run of ast-grep that fails is said with what it wrote to stderr, beside its exit code (the SDK, v0.12.0).
- A run names an `sgconfig.yml` of its own, with `ruleDirs: []`, by `--config`. Before, ast-grep took the first
  `sgconfig.yml` from the working folder upward, whose `languageGlobs` could give a file another language, or none.
- A file of a language no rule names is refused before the run, by name. ast-grep passes over it without a word, so
  the run read as clean.
- A `rules.yml` of more than 1 MiB, which reaches the plugin without its bytes and so unchecked, is refused.
- An exit of 1 with no match of severity error read is a run that did not run.
- Built with SDK v0.12.0: the answer for a failed run holds the first lines of the tool's stderr.

## 3.1.0

Since 3.0.0.

**Changed**

- The merge refuses a project rule that changes a rule of the preset: a rule with a preset rule's id may only repeat
  it. One that changes a member, or adds one (`kind`, `ignores`, `files`), is refused by the rule's id. 3.0.0 joined
  it over the preset's rule. A project that did this gives its rule an id of its own, and turns a preset rule off by
  gragas's exemption or rung.
