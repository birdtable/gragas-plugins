# dependency-cruiser

The dependency-cruiser plugin wraps the SDK's plan (see the ESLint plugin's README): its config may be a JS module, so the
config round cruises the plugin's own empty `probe.js` at the isolated level, and the entries are the forbidden rules of
the rule set the JSON report says it used (`/summary/ruleSetUsed/forbidden`), keyed by name, with a rule's `to` as the
value and its `from` as the options. The plan refuses a config that extends, imports or requires a file by a relative
or absolute path, since it places only the config and the built file; an extends of the built file is read before the
run, and an extends of a package is the tool's to resolve. It also refuses a config sent without its bytes, as one of
more than 1 MiB is.

`build` writes `.gragas/presets/dependency-cruiser/.dependency-cruiser.json`, whose `forbidden` holds each rule the root's
entries turn on, whole (`name`, `severity`, `from`, `to`), a trial one and one set to warning at `warn`; one left out or
set to report is not written. It adds the file to the `extends` of the project's config by a relative path. It names as
not done a file or folder an entry leaves aside, a rule that only some folders set otherwise, and a changed value. It
refuses a rule with no `from` or no `to`, which dependency-cruiser does not load, a `from` that holds `config.options`, as
an entry read from a config with options does, and two bindings that state one rule name otherwise.

`compare` reads the built file and the winning JSON config at the root, with the files it extends by a relative path. A
lower severity than the entries want is weaker, a higher one stricter, a rule of the project's own extra, and one the
built file does not hold missing. A config of code, an extends of a package and a rule whose `from` or `to` differ are
listed as not compared.

Its cases are made against dependency-cruiser
18.9.0, with the scratch folder written `/s`; case 1-entries is the tool's run over the file case 11-build writes, the
read-back of check C23.

A rule's example may be a folder of modules, `good/` or `bad/`, for a rule that needs two of them to fire: the folder's
files are cruised in one run. A finding is on the file its violation is from. A fixture that is not in the report's module list ends the run as not
run, with the file's name. Every run asks `depcruise --info` first, and a fixture whose longest extension that table
does not mark as readable ends the run as not run. In the tool's own install, as recorded, the table marks `.ts`,
`.tsx`, `.d.ts`, `.mts`, `.cts` and `.vue` as not readable, so a TypeScript or Vue fixture ends as not run. At 18.9.0 a
fixture the config's `exclude` matches was not listed, so it ends the run as not run (case 14). It has not been run on
macOS, where a tool that prints a folder's resolved name would end the run as not run.

## The config's options

A config's options can change what a check finds. What the plugin does with 18.9.0's options:

- The built file sets `tsPreCompilationDeps` to `true`, so that a cycle made by `import type` alone is seen. Every
  other rule sees those imports too; one that should not says `"dependencyTypesNot": ["type-only"]` in its `to`. A
  project's own `options` win over it key by key, and its other keys stay beside it. TypeScript must be installed where
  the tool finds it, or a TypeScript file ends the run as not run. A project with none gets the tool's warning
  `missing-tsc-transpiler`, which changes neither its findings nor its exit code.
- Said in every entry, under `config.options`, where the report prints it at other than its default, or than the value
  the built file sets: `doNotFollow`,
  `exclude`, `includeOnly`, `focus`, `reaches`, `collapse`, `maxDepth`, `moduleSystems`, `tsPreCompilationDeps`,
  `detectJSDocImports`, `detectImportsInAmbientModules`, `detectProcessBuiltinModuleCalls`, `exoticRequireStrings`,
  `externalModuleResolutionStrategy`, `preserveSymlinks`, `combinedDependencies`, `skipAnalysisNotInRules`,
  `knownViolations`, `ignoreKnown`, `enhancedResolveOptions`, `parser`, `baseDir`, `tsConfig`,
  `webpackConfig`, `baseline`, `prefix`, `suffix`, `experimentalStats`, and any option the plugin does not know that
  the report prints. None of these is refused. A config that leaves findings out by one of them shows it there.
- `tsConfig` and `webpackConfig` name another file, and a run places the config alone: a named file that is not there
  ends the run as not run (cases 20 and 22).
- `babelConfig` is not supported: the plan refuses a config that sets it, and a report that says it ends the run as not
  run. Take the key out, or set it to `null`.
- `builtInModules` is not supported: the plan refuses a config that names it. A run whose report marks a module as one
  of Node's own that is not in the plugin's list of Node 22's module names, or does not mark an import written as one of
  those names, ends as not run, and names it.
- `extraExtensionsToScan` is not supported: the plan refuses a config that names it. Take the key out.
- The plan looks for these three keys in the config's code, not in its comments. A text counts where it holds a `{`, a
  key followed by `:` or `=`, or no space and a key that is the whole text or part of a path. A config with a `/` that opens no
  comment (as a pattern does), a template with `${`, `<!--`, `-->` or a part left open is read whole, less its comment
  lines. A key that a config builds from parts is not seen; whether a report prints `extraExtensionsToScan` has not been
  recorded, so do not rely on the run to find it.
- Every cruise runs with `--no-cache`.
- `highlight`, `affected`, `forceDeriveDependents` and `progress` are not in the report.
- `metrics` and `reporterOptions` change the report's extras, not its violations.
- `compare` does not judge a config whose `options` hold anything that can change what a check finds: an option off its
  default is named as not read, an option the plugin does not know among them, and `tsPreCompilationDeps` at anything but
  `true`, its default `false` included. No line is given for one at its default,
  for one that only says how the run is given or reports (`args`, `rulesFile`, `metrics`, `reporterOptions`,
  `progress`, `outputType`, `outputTo`), or for a `doNotFollow` that names `node_modules` alone.

`gragas check` does not read this tool yet.

## What works today

Installing this plugin does not make `gragas check` use it. check does not compare a project's dependency-cruiser config with its
rules yet: when a rule binds dependency-cruiser, it prints
`dependency-cruiser: no reader is held for this tool, so its rules were not checked`.

- `gragas build` writes the file above from the rulebook's bindings.
- `gragas prove --level sandboxed` runs the rules' example pairs, where this system has a sandbox; `--level isolated`
  runs them without one. With no `--level` it leaves the tool out and says so.
- `gragas plugin record` records a run of the tool.

`report` counts the violations of the project's own `depcruise --output-type json` run by rule and by the file they are
from. A report that is empty, cut off, of another form or of no cruised module is an error, never a count of none. Start
the run at the repository's root: the report names files from the folder it was started in.

## Setting dependency-cruiser up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install dependency-cruiser in a folder of its own outside every project, at a version in the plugin's
range (`>=18.7.2 <19.0.0`):

```sh
npm install --prefix /home/me/tools/dependency-cruiser dependency-cruiser@18.9.0
```

For a TypeScript project, install TypeScript 6 in the same folder (add `typescript@^6` to the line): the tool looks for
it from its own folder.

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "dependency-cruiser@18.9.0": "/home/me/tools/dependency-cruiser/node_modules/.bin/depcruise"
    }
  }
}
```

To name it for every project, write the `dependency-cruiser@18.9.0` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
