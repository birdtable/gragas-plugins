# Changelog of the dependency-cruiser plugin

## 5.0.0

Since 4.0.0.

- `build` writes the config and `compare` reads the project's own. The project's config extends the built file.
- The built file sets `tsPreCompilationDeps` to `true`, so every rule sees imports by `import type` too, one on layers
  or on development dependencies as well as one on cycles: a project that breaks a rule by an `import type` alone is
  red. `compare` names a config that sets it to `false`.
- Built on gragas-plugin-sdk at commit 3b464163.
- A project's config with an option off its default that can change what a check finds (`exclude`, `includeOnly`,
  `focus`, `maxDepth`, `moduleSystems` and any other, but for a `doNotFollow` of `node_modules`), and a JavaScript
  config, are "not judged".
- A changed value that `build` cannot give is named under `not_done` as `change`, so `check`
  says that the rule is not checked at that value.

**Added**

- `report`: the violations of a report of `depcruise --output-type json`, counted by rule and file.
- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.

## 4.0.0

Since 3.1.1. A major version: the manifest is plugin.json, where it was manifest.json. It is the only version the folder
holds.

The preset refuses an entry it cannot write (another target, or one of two that set a rule otherwise), by name, where
it left it out with a note.

## 3.1.1

Update from 3.0.1.

**Changed**

- A rule's example may be a folder of modules, `good/` or `bad/`: one run cruises its files together, and a finding is
  on the file it names. The manifest says `pair_trees` and needs `pair-trees`, so gragas 0.3.0 or later is needed.
- A rule's comment or name, or a comment in a JavaScript config, that holds `babelConfig`, `builtInModules` or
  `extraExtensionsToScan` no longer has the config refused. A key that is set is refused as before.
- A run ends as not run where the report names extensions to scan.

## 3.0.1

Update from 3.0.0.

**Changed**

- A config that names `builtInModules` or `extraExtensionsToScan`, or sets `babelConfig`, is refused: take the key
  out.
- A run ends as not run where the report marks a module as one of Node's own that is not in the plugin's list of
  Node 22's module names, or does not mark an import written as one of them, and where a fixture has an extension the
  tool does not mark as readable.
- Each entry says the config's options that the report prints, under `config.options`.
- A preset refuses an entry whose options hold `config.options`.
