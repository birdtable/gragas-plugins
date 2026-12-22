# dependency-cruiser

The dependency-cruiser plugin wraps the SDK's plan (see the ESLint plugin's README): its config may be a JS module, so the
config round cruises the plugin's own empty `probe.js` at the isolated level, and the entries are the forbidden rules of
the rule set the JSON report says it used (`/summary/ruleSetUsed/forbidden`), keyed by name, with a rule's `to` as the
value and its `from` as the options. The plan refuses a config that extends, imports or requires a file by a relative
or absolute path, since it places only the config; an extends of a package is the tool's to resolve. It also
refuses a config sent without its bytes, as one of more than 1 MiB is. The SDK's list
placement writes bare names, and `forbidden` is a list of mappings, so the plugin writes each rule whole (`name`, `severity`,
`from`, `to`) in place of its name, keeping the declarative preset's choice of entries and its notes. The preset refuses
a rule with no `from` or no `to`, which dependency-cruiser does not load. Its cases are made against dependency-cruiser
18.9.0, with the scratch folder written `/s`; case 1-entries is the tool's run over the file case 11-preset writes, the
read-back of check C23.

A finding is on the file its violation is from. A fixture that is not in the report's module list ends the run as not
run, with the file's name. A file given by name is listed even when the tool has no compiler for it, so
every run asks `depcruise --info` first, and a fixture whose longest extension that table does not mark as readable ends
the run as not run. The list does not prove that an excluded fixture was read: it is listed too. It has not been run on macOS, where a tool that prints a folder's resolved name would end the
run as not run.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's dependency-cruiser config with its
rules yet: when a rule binds dependency-cruiser, it prints
`dependency-cruiser: no reader is held for this tool, so its rules were not checked`.

- `gragas preset` writes `.dependency-cruiser.json` from the rulebook's bindings.
- `gragas prove --level sandboxed` runs the rules' example pairs, where this system has a sandbox; `--level isolated`
  runs them without one. With no `--level` it leaves the tool out and says so.
- `gragas plugin record` records a run of the tool.
