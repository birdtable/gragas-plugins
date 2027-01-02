# Changelog of the eslint plugin

## 5.2.2

Since 5.2.1. It is the only version the folder holds.

**Fixed**

- The plan of a large config reads the config's text a few times, whatever the number of folders it ignores, and so
  takes less time.

## 5.2.1

Since 5.2.0. It is the only version the folder holds.

**Fixed**

- The built file defines the plugin `trial-bans` once, and every place with rules on trial takes it. ESLint lints a
  file that two such places share, and reports the enforced rules and the ones on trial.

## 5.2.0

Since 5.1.3. It is the only version the folder holds.

**Added**

- The manifest says where pnpm puts the tool (`installed_at`, `installed_link`, `version_ends_at`), so `check`
  holds the version the project uses to the versions the plugin serves. With npm or Yarn the version stays not
  known. An engine without `installed-at`, `installed-link` and `version-ends-at` refuses the plugin.
- A rule of a prefix the plugin does not register is imported from the code its entry names (`checker`).
- `report` counts the file of the project's own `eslint --format json` by rule and file.
- `comments` lists the comments of source files that switch a rule off or set one.
- A pair of folder trees can prove a rule on a file's or a folder's name.
- An entry whose files name `.astro` is written for them, with `astro-eslint-parser` 1.4.0, which the build then
  needs. `compare` judges it by what ESLint prints for an `.astro` file, and `comments` lists the comments of those
  files. The install line brings the parser.
- The zones of `import-x/no-restricted-paths` are read from the repository's root, in a run from any folder, and imports
  are resolved by `eslint-import-resolver-typescript` 4.4.6, which the build then needs.
- A proof of an example runs the built file from `.gragas/presets/eslint`, where a project has it, so the paths it
  writes from the repository's root start there too.
- A proof of `import-x/no-extraneous-dependencies` places a `package.json` that declares no dependency, where the
  example brings none.
- The rules of `eslint-plugin-better-tailwindcss` 4.12.0, for Tailwind 4. Each names the project's stylesheet, from the
  repository's root. Where that is not there, each rule reports every linted file as not judged, and the other rules
  judge as before.
- A `.css` file handed to ESLint beside a file it linted, and that no config takes, counts as no finding.

**Changed**

- The built file holds a checksum of itself. The read of that file, whole and unchanged, has no
  `scope.notJudgedFor`, so a project that takes the built file and adds nothing is judged as the release is.
- A config that imports a file of its own folder by a relative path is judged, with what that file imports. The
  manifest says `config.project`, so `gragas` gives the read those files.
- Where an entry has options and no value, a value the project changed takes the options' place, as gragas puts it:
  a string or a number is written as the rule's one option, and an object as its options.
- `eslint.shown.mjs` is a config ESLint runs: the rules at report and the values that
  wait, and no other rule. `gragas` prints the line that runs it (`wiring.run_line_shown`).
- The built file ignores `vendor` and `.venv` folders, at any depth.
- A config that takes the built file, and whose own prints fit in one round, has that file read in a
  round of its own: ESLint's prints run side by side after the read. Folders past the limit are
  named.
- `compare` gives a line whose value alone differs from the entry's as the two values, so a project can keep its
  own.
- `compare` gives a folder whose `.astro` file got no print as unread, and calls no rule missing there.
- A config that writes out ESLint's own ignore of `.git` counts as no difference.
- A row `compare` gives for the root package begins with `the root: `.
- Where a folder holds two configs, the one ESLint reads is judged and `compare` says so; the
  other one's lines and folders are not counted.
- The manifest names the config files `check` compares.
- A rule or ban whose scope holds no probed file is judged in the folders the config names. Where none of them is in the
  scope, it is `missing` only if the config takes no built file and names it nowhere, and `unseen` otherwise. A ban
  whose rule got another list in its scope is a weaker line, not `unseen`.
- A folder, or the root, whose own files of one kind or of every kind an entry leaves out, while the entry holds such
  files below it, is `unseen`.
- `compare` reads the prints of the folders that only the built file names.
- A known difference is a line that names the rule and its folders, also where no direction is known.
- `compare` says what it cannot see whole: a pattern no print answers, ignored files, files no config is printed for,
  and an object taken from a package or made in a way that cannot be followed. It covers nothing beside one.
- The manifest needs `built-results`. `compare` judges the defaults ESLint fills in against its print of the built
  file.
- What `compare` cannot see whole is an `unseen` row, and a weaker line carries the project's whole value: each
  file kind's where the two differ, and each written value with the `files`, `ignores` and
  `basePath` of every object around it.
- A rule or ban the config holds as off is a `weaker` line, with its file, its folders and the value in force.
  `missing` is for one the config does not hold.
- A config that ignores `node_modules` is judged, with no print asked for there. A pattern that takes a folder below
  it back in is named as not looked at.
- The `theirs` of an extra setting holds its `name`.
- `compare` reads a long config once.
- The prints of a config read are marked as ones that may run side by side, and the garbage
  collector runs only near 128 MiB.

## 5.1.3

Since 5.1.2. It is the only version the folder holds.

**Changed**

- `entries` reads each of ESLint's prints once in a call.

## 5.1.2

Since 5.1.1. It is the only version the folder holds.

**Changed**

- The manifest says what `compare` cannot name, a rule a project sets twice, and the try that showed it.

**Fixed**

- A config read starts no ESLint for `dist`, `coverage` or `.cache` where the config's own list ignores the
  folder as a whole, names it nowhere else and takes nothing unread after that ignore but the rulebook's list: ESLint has no
  config to print there. Any doubt keeps the two starts.

## 5.1.1

Since 5.1.0. It is the only version the folder holds.

**Changed**

- A config read takes comments, quoted texts and blanks as JavaScript does: a line comment and a regular expression end
  at LF, CR, U+2028 or U+2029, a quoted text at LF or CR, a `#!` first line is a comment, and a key is found whatever
  blank stands before its colon.
- A config read names `<!--` and `-->` in code, and a pattern carried over a line's end, as not followed.

## 5.1.0

Since 5.0.1. It is the only version the folder holds.

**Changed**

- A config read gives the option of `no-cond-assign` and of `import-x/consistent-type-specifier-style` as the entry's
  `value`, and ranks it: `always` is tighter than `except-parens`, and `prefer-top-level` than `prefer-inline`.
- A config that ignores `.gragas/presets` again, in `globalIgnores` or beside a `files` key, gives no rule an exception
  for that folder.

## 5.0.1

Since 5.0.0. It is the only version the folder holds.

**Changed**

- A config read of a project with no ESLint config at the root of its repository says so, and, where `.gragas` is at
  that root, says to add `eslint.config.mjs` there with the lines `gragas init` prints. The rules stay not checked until
  the file is there.

## 5.0.0

Since 4.0.1. A major version: the manifest is of plugin contract 4. It is the only version the folder holds.

**Changed**

- `preset` is gone; `build` takes its place. It is given each package's entries and the project's decisions, and holds
  a package's rules without the packages below it.
- The built file is `eslint.config.mjs`, no longer `eslint.config.js`.
- The line a project imports changes: `import preset from "./.gragas/presets/eslint/eslint.config.mjs";`.
- `compare` is in the manifest. ESLint's config takes in the built one, so there is no `build.own`.
- A folder that the config ignores as a whole is no longer named under `scope.notFor` in each rule's options, which
  made every rule not judged. Each rule that is on has an exception for it, so `gragas check` fails where the folder
  holds a tracked file of an ending the built file lints and only counts it where it holds none. The manifest needs the
  `entry-except` feature.

**Added**

- The built file ignores gragas's preset folder, `.gragas/presets/`, and switches `import-x/no-default-export` off in
  ESLint's own config file, at the root and in each package's folder: ESLint reads a config by its default export alone.
- A config that imports the built file is read for its rules, where the built file is in git and at or below the
  config's own folder. Any other relative import is refused as before. The folders the built file names are read too,
  and any left out for want of steps are named.
- A rule on in folders the config names and not at the root has an entry that names them under `scope.onlyFor`.
- `build` also writes `eslint.shown.json` for the rules at report, names under `not_done` what it could not do, and
  names under `requires` the packages the built file imports.

## 4.0.1

Update from 4.0.0. The manifest file is `plugin.json`. Nothing else changes.

## 4.0.0

Update from 3.2.1. A major version.

**Changed**

- A message that ESLint suppresses is a finding at its own severity, and its text ends by saying what silenced it.
- The preset writes the `storybook/*` rules for story files alone, and `storybook/no-uninstalled-addons` for the main
  file of `.storybook`; a read takes them from the same files.
- A react-x `version` written as x.y.z is no difference from the preset. Below 19.0.0 it stays one on
  `no-context-provider`, `no-forward-ref`, `no-unstable-context-value` and `no-use-context` of `@eslint-react`.

**Added**

- A rule on at the root and not on, or weaker, in a folder that the config's `files` or `ignores` name has that folder
  under `scope.notFor` in its options. A read takes 23 such folders at most,
  21 with storybook.
- What the read finds in the config's own text and does not look at is named under the entry `scope.notLookedAt`: a pattern it does not follow,
  `files` or `ignores` that are built or imported, `basePath`, and a computed or escaped key of an object that holds
  `rules`, `plugins` or `languageOptions`.
- A rule that is on, and that such an object sets to anything but `error` or 2 under the rule's own name, written in
  that object in the project's text, names what was not followed under `scope.notJudgedFor` in its options, so
  `gragas check` calls it not judged.
- The same member names a folder, or `**/*.ts`, where ESLint prints a rule at the root's severity with other options,
  unless the project's config takes the built file and adds nothing to it.
- A config that sets `linterOptions.noInlineConfig` has the entry `linterOptions.noInlineConfig` in its read.

**Not seen**

- An object for files the read can't follow, whose rules come under a name from elsewhere, by a spread inside `rules`
  or under a computed key inside `rules`: `{ files: ["**/*.test.ts"], rules: testRules }`,
  `{ files: ["**/*.test.ts"], extends: [testConfig] }`, `{ files: ["**/*.test.ts"], rules: { ...relaxed } }` or
  `{ files: ["**/*.test.ts"], rules: { ["no-eval"]: "off" } }`. `gragas check` says nothing of what they switch off.

## 3.2.1

Since 3.2.0.

**Added**

- The preset registers one more plugin: `@eslint-react` (`@eslint-react/eslint-plugin` 5.28.8), and the install line
  names it. Its rules that need types stand on TypeScript files alone, so a `.jsx` file gets nothing from them.
- The read of a config reports `settings["react-x"]`, in the options of each `@eslint-react` rule that is on.

**Changed**

- The exit of a run is judged once, over all its files: other than 0 with no finding read, ESLint did not run. An
  exit below 0 did not run.
- A config of more than 1 MiB, which comes without its bytes, is refused.
- A failed run quotes the start of ESLint's stderr.

## 3.2.0

Since 3.1.0.

**Added**

- The preset registers two more plugins: `react-refresh` (`eslint-plugin-react-refresh` 0.5.8) and `storybook`
  (`eslint-plugin-storybook` 11.0.6), and the install line names them.
- Several bans can stand under `no-restricted-imports` and `no-restricted-syntax`, each under a key with a name
  (`no-restricted-syntax:for-in`). The preset merges them into the one setting ESLint holds, and a finding and a config
  read name the ban. `@typescript-eslint/no-restricted-imports` takes no named ban, because it gathers
  `allowTypeImports` over all its paths and patterns, so one ban could lift another for type imports.
- A rule that takes several strings, such as `@eslint-community/eslint-comments/no-restricted-disable`, takes a list of
  them. 3.1.0 refused every list.

**Changed**

- `@tanstack/query/no-void-query-fn` needs types, so it is written for TypeScript files with `projectService`. It
  reported nothing without them.

**Fixed**

- A finding names its file, and a run over several files reads every file's result, not the first one's alone. A file
  that ESLint answers no result for ends the run as not run. In 3.1.0 a finding named no file, so a proof counted
  none of them.
- An unused `eslint-disable` directive, which ESLint prints with no rule id, made the whole output of a run unreadable.
  It is now a finding of `linterOptions.reportUnusedDisableDirectives`. A file ESLint cannot parse is answered as not
  linted.

## 3.1.0

Since 3.0.0.

**Added**

- The preset registers three more plugins: `vitest` (`@vitest/eslint-plugin` 1.6.28), `check-file`
  (`eslint-plugin-check-file` 3.3.2) and `i18next` (`eslint-plugin-i18next` 6.1.5), and the install line names them.
  3.0.0 refused a rule of any of the three.
- `vitest/unbound-method` needs types, so it is written for TypeScript files with `projectService`.

**Changed**

- The install line also names `@typescript-eslint/scope-manager` and `@typescript-eslint/utils` at 8.74.0, so the
  tree holds the one version of typescript-eslint the line pins, and not a newer one the three new packages would take.
- The install line takes `@vitest/eslint-plugin`, which needs Node 22 or later.
- typescript-eslint's parser reads every file the preset lints, not the TypeScript files alone.
- A rule switched off is written as `"off"`. 3.0.0 wrote the text `"0"`, for which ESLint refuses the whole file.
- An entry of severity `info`, or of none, is refused by its name, unless it is on trial and so written as `warn`.
  ESLint has no level for either, and 3.0.0 wrote them with none, which ESLint refuses too.
- Two rules no longer stand on JavaScript files (`js`, `mjs`, `cjs`, `jsx`), only on TypeScript ones:
  `@typescript-eslint/explicit-module-boundary-types`, since it asks for type annotations, which a JavaScript file
  cannot hold; and `@typescript-eslint/no-require-imports`, since it forbids `require()`, which is how a `.cjs` file
  imports.
- A binding's `value` that is a string or a number is written as the rule's one option. 3.0.0 refused every value.
- A config read gives the option of `@typescript-eslint/return-await` as the entry's `value`, not as `options`.
- Rank orders one pair of values: for `@typescript-eslint/return-await`, `in-try-catch` is tighter than
  `error-handling-correctness-only`. There is no order for any other value or rule. 3.0.0 ordered 0, 1 and 2, which says
  nothing about an option.

**Fixed**

- Linting a JavaScript file no longer crashes on a typescript-eslint rule that asks for the parser's services. 3.0.0
  gave JavaScript files another parser too: with `@typescript-eslint/consistent-type-imports` bound, ESLint stopped
  with an error on any `js`, `mjs`, `cjs` or `jsx` file, and `explicit-module-boundary-types` and
  `no-useless-constructor` crashed on such a file with an export or a class.
