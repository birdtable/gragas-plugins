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
the run as not run. At 18.9.0 a fixture the config's `exclude` matches was not listed, so it ends the run as not run (case 14). It has not been run on macOS, where a tool that prints a folder's resolved name would end the
run as not run.

## The config's options

A config's options can change what a check finds. What the plugin does with each of 18.9.0's:

- Said in every entry, under `config.options`, where the report prints it at other than its default: `doNotFollow`,
  `exclude`, `includeOnly`, `focus`, `reaches`, `collapse`, `maxDepth`, `moduleSystems`, `tsPreCompilationDeps`,
  `detectJSDocImports`, `detectImportsInAmbientModules`, `detectProcessBuiltinModuleCalls`, `exoticRequireStrings`,
  `externalModuleResolutionStrategy`, `preserveSymlinks`, `combinedDependencies`, `skipAnalysisNotInRules`,
  `knownViolations`, `ignoreKnown`, `enhancedResolveOptions`, `parser`, `baseDir`, `tsConfig`, `babelConfig`,
  `webpackConfig`, `baseline`, `prefix`, `suffix`, `experimentalStats`, and any option the plugin does not know that
  the report prints. None of these is refused.
- `tsConfig`, `babelConfig` and `webpackConfig` name another file, and a run places the config alone.
- `cache` writes a folder: every cruise runs with `--no-cache`, which overrides it.
- `builtInModules` can leave a finding out and the report does not print it: the plan refuses a config that names it.
- The report does not print these, and none leaves a finding out or writes a file: `extraExtensionsToScan` (adds
  files), `highlight` (marks), `affected` (ignored in a config), `forceDeriveDependents`, `progress`.
- `metrics` and `reporterOptions` change the report's extras, not its violations.

A config that is a JS module, that extends a package, or that is JSON and writes the name with an escape (`\u006f`
for `o`), can set `builtInModules` where the plan does not see its name.
`gragas check` does not read this tool yet.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's dependency-cruiser config with its
rules yet: when a rule binds dependency-cruiser, it prints
`dependency-cruiser: no reader is held for this tool, so its rules were not checked`.

- `gragas preset` writes `.dependency-cruiser.json` from the rulebook's bindings.
- `gragas prove --level sandboxed` runs the rules' example pairs, where this system has a sandbox; `--level isolated`
  runs them without one. With no `--level` it leaves the tool out and says so.
- `gragas plugin record` records a run of the tool.
