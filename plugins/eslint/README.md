# eslint

The ESLint plugin. From 1.1.0 its preset is a flat config array, and the bare `{ rules }` object of earlier bundles is
not written any more.

## Setting ESLint up for gragas

gragas does not start a program inside the project, since any commit could change it. So it needs an ESLint of its own:

1. Install ESLint in a folder of your own outside the project, at a version in the plugin's range (4.0.0:
   `>=10.13.0 <11.0.0`):

   ```sh
   mkdir ~/gragas-eslint
   cd ~/gragas-eslint
   npm install --save-exact eslint@10.16.0
   ```

2. Name its `node_modules/.bin/eslint` under `tool-paths` in gragas's settings file
   (`~/.config/gragas/settings.json`). Both paths are absolute, and the project's is written with no link in it, as
   `pwd -P` prints it.
3. Set `sandbox: netblock` in the same file: an ESLint config is code, and gragas reads it only behind that block.

```json
{
  "version": 1,
  "sandbox": "netblock",
  "tool-paths": {
    "/path/to/your-project": {
      "eslint@10.16.0": "/path/to/gragas-eslint/node_modules/.bin/eslint"
    }
  }
}
```

Your project's own `node_modules` stays as it is: your config's imports come from there.

Two things stop it behind the block, and the refusal names each:

- A package manager may write `.bin/eslint` as a shell script (pnpm does). Name the package's own script instead,
  `node_modules/eslint/bin/eslint.js` in the folder you installed it in.
- `node` has to be on `PATH` and be node's own program, not a version manager's script. Put node's own folder first.

The block works on Linux on amd64 and arm64, with Landlock on and a kernel that has its signal fix: kernel.org's
6.12.24, 6.13.12 and 6.14.3 or later in those series, and every release from 6.15. It works on macOS too: reading an
ESLint 10.16.0 config behind the block was recorded on both. On any other system, Windows included, gragas cannot read
an ESLint config.

## The config files `check` compares

`check` compares each of `eslint.config.{js,mjs,cjs,ts,mts,cts}` that a package's folder holds: the names ESLint 10
looks for, in its order (`FLAT_CONFIG_FILENAMES` in `lib/config/config-loader.js` of ESLint v10.13.0). No name ESLint
looks for is left out. A legacy eslintrc is not one of them, since ESLint 10 does not read it.

## Build

`build` writes `eslint.config.mjs`, which gragas places in `.gragas/presets/eslint/`. The project's own config takes it
in (see "What a project writes"), and `build` answers the line for that. It is given each package's entries and the
project's decisions about them:

- a package's rules hold in its folder, without the folders of packages below it: a file belongs to its deepest package;
- a rule **left out** is not written, or is set `off` for the folders it is left out of;
- a rule at **warn** is set to `warn` on the files the rule's own object holds;
- a rule at **report** is left out of the config, and held in `eslint.shown.mjs`, a config the build never loads and
  `gragas` prints a line to run. It holds the values that wait for a person too, and no other rule, and nothing of the
  project's own config. A rule at report in one folder of a package runs on the whole package there. It reports no
  disable comment as unused. It registers the plugins the built file loads, with no rule of them; a comment that names a rule
  of `trial-bans` or of a plugin of the project's own is still reported, as a rule that was not found;
- a **changed** value is written over the entry's, in the folders the change names.

Three things of the built file are no decision of a project's, and are in it for every project:

- gragas's own preset folder, `.gragas/presets/`, is ignored: the files there are placed by gragas, and are not the
  project's to mend;
- `**/vendor/**` and `**/.venv/**` are ignored: vendored code and a Python environment are not the project's source,
  and ESLint on its own leaves out neither;
- `import-x/no-default-export` is `off` in ESLint's own config file, `eslint.config.{js,mjs,cjs,ts,mts,cts}`, in the
  folder the config stands in and in each package's folder below it, where the build writes the rule at all. ESLint
  reads a config by its default export alone, so the file cannot be written another way. The rule stays on everywhere
  else, and every other rule stays on in the config file.

The read of a project's config skips these two objects as the build writes them, so neither is read as something the
project loosened. An object of the project's own that switches the rule off is read as any other is.

Where `build` cannot do what a decision asks, its answer says so under `not_done`, with the rule, the folder and why:
for one, a key that another rule of the same entry still needs as an error. It also answers under `requires` the
packages the built file imports, with the rules that need each.

`compare` reads what ESLint printed of the project's own config against the same entries, and says for each rule
whether it is covered, stricter, weaker or extra. A print holds no line numbers, so an answer names the file with line 0.
A rule that the project's config holds as off is weaker, whether or not its entry names files: the line gives the file,
the folders and the value in force, which is what recording it needs. Only a rule that the config does not hold at all
is missing. An extra line is a setting that no rule explains, and its `theirs` holds the setting's `name`.
Where a line's two sides differ in the value alone, `ours` and `theirs` are the values. Where severity or options
differ too, each is an object that says them.

A rule on trial is built as `warn`, so the project's `warn` and `error` are both the entry. `off` is not, and neither is an
option that lets more through.

With no print the file is unread. `gragas check` does not ask `compare` of this plugin: what it says of a project's
config comes from the read of its rules.

The record of your weaker lines is written from these answers. A config you share as a package, imported by its name
from your `node_modules`, is judged by what ESLint prints with it. What it sets for some folders or files alone may not
be seen: see "Folders with other rules".

A config your own imports from a file, by a path such as `./team.config.js`, is judged with it: the read takes in
each such file, and what those import, and `compare` holds what they name as it holds what the config names. An import
is followed where:

- its path is written out, begins `./` or `../`, and stays in the config's folder;
- the file is a plain file git tracks: one not yet added is not given to the read, and neither is a link;
- the path holds none of `* ? [ ] { } \ ! # %`, and does not lead into `node_modules` or below `.gragas/`.

Anything else refuses the whole config with its reason: such a path from above the folder or absolute, an `import()`
or `require()` of anything but a written text, more than 12 files, and a chain of more than three files, each imported
by the one before. `gragas check` then says that ESLint's rules are not checked and does not pass. A package imported by its
name is not read: it is judged by what ESLint prints with it.

A name the config binds to all that a file gives, by `import team from` or `require`, is followed into that file.
A `require` gives a name all of a file only where the statement ends after it. `compare` says a name taken one by one,
as in `import { rules } from`, and a name the config uses more than once as not followed.

Once the config imports the built file, the read of the project's own config for its rules reads that file first. Two
things are asked of it:

- the built file is in git: placed and not yet added, it is not read, and the read says so ("add it to git");
- the config stands beside `.gragas/`: a config in a folder below, importing the built file from above with `../`, is
  refused by name.

The built file itself imports no file.

The folders the built file names are read too, in the rounds after the first. A read has three rounds of 16 steps, and
each file taken in, the built file too, takes one. Files the config imports itself leave 32 prints; a chain of two
files, one imported by the other, leaves 16, and a chain of three leaves 16 less one for each file at its end. A config
that takes in the built file alone and asks for more than 16 prints has 47. A config whose own folders ask for more
prints than are left is refused with the reason. The folders that get no print are listed under `scope.notLookedAt` as
`not printed: <folder>`, and `compare` gives a package's folder among them as unread.

## The built file

`eslint.config.mjs` is a JS module whose default export is an array of config objects:

- every object has `files`, so no rule applies to a file the project did not mean;
- the rules of core ESLint stand in one object;
- the rules of a plugin stand in an object of their own that registers the plugin under its prefix, with the import of
  its package at the top of the file:

```js
import tseslint from "typescript-eslint";

export default [
  { "files": ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"], "rules": { "no-var": ["error"] } },
  {
    "files": ["**/*.{js,mjs,cjs,ts,mts,cts,jsx,tsx}"],
    "plugins": { "@typescript-eslint": tseslint.plugin },
    "rules": { "@typescript-eslint/no-array-constructor": ["error"] }
  }
];
```

The import is resolved from the project that holds the file, so it works under pnpm's isolated linker, with no hoisting:
the package must be a dependency of the project itself. The manifest's install line names it at an exact version.

## Settings, and keys with no place

One key is a setting and not a rule: `linterOptions.reportUnusedDisableDirectives`. The built file writes it under
`linterOptions`, in an object of its own, with the entry's severity, and a read of the printed config reports it. It
takes no options. ESLint prints it in every config (`warn` unless the project says otherwise), so every read holds it.

Any other key with a dot, and the name of a config object's member (`ignores`, `languageOptions`, `globals`,
`allowDefaultProject` and the like), is refused by name. These name the project's own folders, so they stay in the
project's own `eslint.config.mjs`.

A rule's options are written as they are, nested objects included. A binding's `value` that is a string or a number is
written as the rule's one option: `["error", "error-handling-correctness-only"]`. A read of a config gives the option
back as the entry's `value` for `@typescript-eslint/return-await`, `no-cond-assign` and
`import-x/consistent-type-specifier-style`. For every other rule it stays the entry's `options`. In each pair the second
is tighter than the first:

- `return-await`: `error-handling-correctness-only`, `in-try-catch`
- `no-cond-assign`: `except-parens`, `always`
- `consistent-type-specifier-style`: `prefer-inline`, `prefer-top-level`

The two import styles are opposites, and the plugin ranks `prefer-inline` as the weaker one. There is no order for any
other value or rule, so another changed value is neither tighter nor looser.

A value that is an object or a boolean, and a value beside options, are refused by name. So are options that are a
plain string: that is a binding's `value`.

A few rules take several strings, each an option of its own: `no-restricted-disable` of
`@eslint-community/eslint-comments`, `no-restricted-globals`, and the three rules of the next section. For these a
binding's `value` or `options` may be a list of two or more strings, written as
`["error", "event", "name"]`, and a read gives it back as `value`. A list of one is refused: state that one string as a
plain string `value`, which is written as `["error", "event"]` and read back as the same string. For any other rule a list
is refused.

## Several bans under one rule

ESLint holds one setting for `no-restricted-imports` and for `no-restricted-syntax`, so each ban is bound under a key
of its own, the rule's key with a name of lower-case words and hyphens: `no-restricted-syntax:for-in`.
`@typescript-eslint/no-restricted-imports` takes no named ban, because it gathers `allowTypeImports` over all its paths
and patterns, so one ban could lift another for type imports. A ban's content is in `options`:

- imports: an object with `paths`, `patterns` or both, each a list of objects (`{ "name": "lodash" }`,
  `{ "group": ["../../*"] }`);
- syntax: `{ "selector": "ForInStatement", "message": "..." }`, the message optional.

The preset merges them into the rule's one setting, in the order of the keys. Every message opens with the ids of the
rulebook rules behind it and the name, `[ts.imports.1/lodash] ...`, so a finding says which ban it breaks. A finding
with no such opening is one of the plain key. Refused by name: the plain key beside named ones, two bans of one rule at
two severities, one selector twice, and `allowImportNames` against `importNames` on one module. A ban that is off is
not written, and a note names each. Bans on trial beside enforced ones stand under the rule's second name,
`trial-bans/no-restricted-imports` or `trial-bans/no-restricted-syntax`, at warn, and a waiver of one takes that name. A waiver of the
core rule's name leaves them on, and a list of rules no comment may disable holds what the rulebook names: the second
name is not added to it.

A waiver comment disables the whole ESLint rule, so it takes the rule's name, without the ban's.

A read counts a ban as held only when its content is in the printed setting; the message alone does not count.

**A project's own bans.** ESLint replaces a rule's setting where a later config object sets the rule again, and does not
merge the two. A project that sets `no-restricted-imports` after the preset therefore loses every ban of the preset,
and a read reports each one missing. To add bans and keep the preset's, take the preset's setting and extend it:

```js
import preset from "./.gragas/presets/eslint/eslint.config.mjs";

const held = preset.findLast((c) => c.rules?.["no-restricted-syntax"]).rules["no-restricted-syntax"];

export default [
  ...preset,
  { files: ["**/*.{js,ts}"], rules: { "no-restricted-syntax": [...held, { selector: "WithStatement" }] } },
];
```

For `no-restricted-imports`, extend the `paths` and `patterns` of the preset's object the same way.

## Findings with no rule

ESLint prints some messages with no rule id. An unused `eslint-disable` or `eslint-enable` directive is a finding of
`linterOptions.reportUnusedDisableDirectives`, at ESLint's severity. A file ESLint cannot parse, and any other message
of no rule, make the run one that did not happen, with ESLint's words: the file was not linted.

## Storybook's rules

The preset writes the `storybook/*` rules for story files alone (`**/*.stories.*`, `**/*.story.*`), and
`storybook/no-uninstalled-addons` for `.storybook/main.*`, as the plugin's own configs do. A read of a config that names
storybook takes them from the prints of such files, and then takes 21 folders at most.

## Folders with other rules

A config read prints the config of a JavaScript and a TypeScript file at the root, and of one in each folder that
`files`, `ignores` and `globalIgnores` name plainly. A pattern names the folders written before its first glob sign, a
leading `**/` passed over: `src/te*/**` names `src/`. With no glob sign, a last part with a dot after its first
character is taken for a file, so `.storybook` is a folder, and the pattern then names the folder that holds the file.
No print is asked for in `node_modules` or below it: ESLint ignores it by itself. A pattern that takes a folder below it
back in, as `!node_modules/ours/`, is said not to be looked at, and no rule then reads covered. A
rule that is on at the root and not on in such a folder has the folder under `scope.notFor` in its options. A rule that is on in such folders and not at the root has an entry that names them under `scope.onlyFor`, and each of
them where it is on for one of JavaScript and TypeScript alone under `scope.notFor` too. A
folder of made files that the config ignores as a whole is left out: `dist`, `build`, `out`, `coverage`,
`.next`, `.nuxt`, `.output`, `.svelte-kit`, `.turbo`, `.cache`, `.vercel`, `storybook-static`. So is
`.gragas/presets`, where gragas puts its built presets. The built file's own ignore of that folder, of `vendor` and of
`.venv` names no folder.

A folder of your own that the config ignores as a whole, so that ESLint prints no config for either file there while
it prints one for both at the root, is not written into any rule's options. Each rule that is on has an exception for
it instead, not on: files `**/<folder>/**/*.js` and the same for `mjs`, `cjs`, `ts`, `mts`, `cts`, `jsx` and `tsx`,
the endings the built file lints. What `gragas check` makes of the exception goes by what git tracks:

- it reaches a tracked file: a finding that names the folder, and the check fails;
- it reaches none, as with a folder a tool writes and git ignores: it is counted, and the check does not fail;
- git's list is not to be had: it is not judged.

A tracked file counts here where it has one of those endings. So an ignored `docs/**` that holds Markdown alone is
counted and does not fail the check, and a file of another ending that only your own config lints, as `.vue`, is not
seen in an ignored folder.

The exception names the folder wherever it stands. So `gen/**` ignored at the root also reaches a tracked
`packages/a/gen/` that is linted, and the check fails for it. A folder where one of the two files still has a config is
told under `scope.notFor` as above, and so is every folder of a project whose root has a config for only one of the
two. The built file names both, so a project that takes it meets this only where its own config leaves out `.js` or
`.ts` files: it ignores them, or does not take the built file for them. A rule has at most 1024 exceptions; past that it has one that says it was not judged.

A folder is only seen where the config names it plainly. A pattern such as `{src,lib}/**` or `packages/*/src/**`, or an
imported list of ignores, gives no exception and so no finding for what it ignores; the read names it under
`scope.notLookedAt` where it can see it.

A pattern with `/./` inside it, as `src/./legacy/**`, keeps the `/./` in its exception. No tracked path holds that, so
such a folder is counted and the check does not fail, whatever it holds.

`gragas check` counts an exception's files from the config's folder. So where a package's own config writes its patterns
from the repository's root, for a run with `-c` from there, an exception for such a folder reaches no file there: it is
counted and does not fail.

A read takes 23 folders at most (21 with storybook) and refuses a config that names more, so a built file read on its
own that names more than 23, as one of a repository with that many packages does, is refused by name. A rule that a folder holds at a weaker severity
than the root has the folder under `scope.notFor` too, and options that are a text or a list are kept there under
`scope.options`. A rule that a folder, or a TypeScript file, has at the root's severity with other options has the folder, or
`**/*.ts`, under `scope.notJudgedFor`, unless the project's config takes the built file and adds nothing to it.

`gragas` reads the release's built file as a config of its own and holds the project to that answer, so that read has
no `scope.notJudgedFor`: what the built file's own objects leave unjudged is the release's. A project that says the
same in an object of its own has the member, and so differs. The read knows the file by the line `build` writes above
its code, `// Checksum of every other line, sha256: ...`, and only where the config is that file whole and the sum
fits. The line finds a changed copy. It is no seal: whoever changes a copy can write a new sum as well. The sum says
that a file is as some build wrote it, not that it is this release's. A copy of another release's file, kept outside
`.gragas`, reads as the release does; `gragas check` holds only the placed file to the release's bytes.

Each folder that is named plainly is read, and the rest is listed in the read under the entry `scope.notLookedAt`: a
pattern with a wildcard or another sign among its folders, one that names files other than by `js` or `ts`,
`files` or `ignores` that are built or imported, and `basePath`. `gragas check` reports no finding for that entry
itself; the project's tools listing shows it. A rule that is on, and that an object with any of these, or with a
computed or escaped key, sets to anything but `error` or 2 under the rule's own name, written in that object in the
project's text, has what was not followed under `scope.notJudgedFor` in its options: they then differ from the preset's,
so `gragas check` calls the rule not judged and names it. What an imported
or spread config object holds for its own folders and files is not seen and not named,
and where a later object sets a rule again for only some of an earlier object's files, the read can show the rule as
those files have it and say nothing of the rest. The read goes by the config's text: it follows keys
and patterns written out in full, and lists under `scope.notLookedAt` an object it cannot follow, one that holds `rules`,
`plugins` or `languageOptions` beside a key that is computed or written with an escape. `files` or `ignores` that reach an
object in another way, as by a spread, are not seen and not named either.

Some loosenings are not seen at all. Where the read can't follow an object's files and the object does not set a
rule under its own name, written out as a key in the project's text, no folder's print shows it and `gragas check` says nothing of it. So it is where the
rules come under a name from elsewhere, by a spread inside `rules`, or under a computed key inside `rules`:

```js
{ files: ["**/*.test.ts"], rules: testRules }
{ files: ["**/*.test.ts"], extends: [testConfig] }
{ files: ["**/*.test.ts"], rules: { ...relaxed } }
{ files: ["**/*.test.ts"], rules: { ["no-eval"]: "off" } }
```

These limits hold for the read alone. `compare` does not call a rule covered beside a whole object taken from
elsewhere, other than the built file and `@eslint/js`'s `recommended` and `all`, and it says as `unseen` such objects,
ignored files and the forms above.

## Disable comments

A message that ESLint suppresses is a finding at its own severity, and its text ends by saying what silenced it. That
holds for a disable comment that cites a waiver too, the form `gragas waive` writes: its words are in the message, and
the finding stays.

A config that sets `linterOptions.noInlineConfig` has the entry `linterOptions.noInlineConfig` in its read. ESLint then
reads no disable comment.

## `.astro` files

Where an entry's files name `.astro`, the built file holds an object for `**/*.astro` with `astro-eslint-parser`, and
typescript-eslint's parser for the script of the file. A rule that needs type information, and one written for
TypeScript files alone, gets no entry for them. ESLint lints no `<script>` block of an `.astro` file, and obeys no
`eslint-disable` written in an HTML comment.

`compare` judges the `.astro` entries by what ESLint prints for a `.astro` file of the root and of each folder it
reads. `entries` takes no rule from those prints, and reports `**/*.astro` as a pattern it did not look at.

## Import zones

Where an entry holds `import-x/no-restricted-paths`, the built file sets the rule's `basePath` to the repository's root,
so the zones are written from the root and hold in a run from a package's folder too. It also sets
`eslint-import-resolver-typescript` 4.4.6, which the build then needs, with every `tsconfig.json` and `jsconfig.json`
outside `node_modules`: an import without an extension, or through a path alias of a package, is resolved. A `basePath`
an entry writes is kept. `entries` leaves out the one the built file writes.

The built file finds the root from where it lies, at `.gragas/presets/eslint`. A proof of an example places it there
too and runs that one. A run of a config that writes such a path and is not the built file as built is refused.

The rule passes over an import it cannot resolve, and says nothing: among others one through an alias that only a
bundler's config holds, one through a `tsconfig` of another name that no `tsconfig.json` references, and one of a
package that is not installed. An import that resolves into a package's built output is judged by where that lies.

## Tailwind classes

An entry keyed `better-tailwindcss/<rule>` runs a rule of `eslint-plugin-better-tailwindcss` 4.12.0, which the build
then needs. It is for Tailwind 4: the project installs `tailwindcss` itself, and the plugin is tested with 4.3.5.

A rule that is on names the project's stylesheet in its `entryPoint` option, and the build refuses one that does not:
without it the rule judges by Tailwind's default theme. `entryPoint`, `cwd` and `tsconfig` are written from the
repository's root, and hold in a run from any folder.

Where the stylesheet is not there, every other rule judges as before, and each of these rules that names it reports
once on each linted file: `not judged: the stylesheet "<path>" is not there`. No class is judged. The report has the
entry's severity: a run with only warnings ends 0, and `--max-warnings 0` ends it 1. While these rules are on trial
the same holds for all of them, since a trial is written as `warn`. What can silence the report:

- a disable comment;
- `--quiet`, which shows no warning, so a run with only warnings shows nothing and ends 0;
- an old entry of the rule in ESLint's suppressions file, which counts by file and rule and takes the report for the
  finding it held.

The rules run the project's own code: the stylesheet's `@plugin` and `@config` files are loaded. What they pass over:

- A `@plugin` that does not load counts as empty, with a line on stderr, so `no-unknown-classes` reports its classes.
- Where `tailwindcss` cannot be resolved from the folder ESLint runs in, or from `cwd`, each rule turns itself off with
  one line on stderr, and the run passes.

## A report of your own run

`report` counts the file of `eslint --format json --output-file <file>` by rule and file. A message counts under each
rule bound to its key for that file, and a ban under its own name. Messages that name no rule are not counted: a file
that did not parse, and an unused disable comment. Messages a comment silenced are not counted either.

## Comments that switch a rule off

`comments` lists, in `.js`, `.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`, `.mts`, `.cts` and `.astro` files, `eslint-disable`,
`eslint-disable-line`, `eslint-disable-next-line`, `eslint` with a rule's setting, `global` and `exported`, each from
its line to the last line it covers. A setting, a global and an export hold in the whole file, above the comment too. A
comment inside a string is listed too: a quote that opens no string would otherwise hide every comment after it. An
`eslint-enable` ends a range only where nothing but blanks and a `{` stands before it on its line. A rule's own words,
such as `falls through` for `no-fallthrough`, are not listed.

## What a project writes

The project's own `eslint.config.mjs` spreads the built file and adds its own objects after it:

```js
import preset from "./.gragas/presets/eslint/eslint.config.mjs";

export default [...preset /* , the project's own objects */];
```

The preset sets typescript-eslint's parser on every file it lints, as typescript-eslint's own base config does, and
`ecmaFeatures.jsx` on `jsx` and `tsx`, so a project adds no parser of its own.

Two typescript-eslint rules are written for TypeScript files (`ts`, `mts`, `cts`, `tsx`) only:
`explicit-module-boundary-types`, which asks for type annotations that a JavaScript file cannot hold, and
`no-require-imports`, which forbids `require()`, the way a `.cjs` file imports.

A rule that needs type information (`no-floating-promises` is one) is written for TypeScript files only, with
`projectService: true`. A project needs a `tsconfig.json` that holds the linted files. `typed_rules.json` says which
rules need types (made by `_pnpm/typed_rules.mjs`); a typescript-eslint rule it does not know counts as one. A run
whose config set holds no `tsconfig.json` places one with `strict: true`, so a typed rule may answer otherwise there
than under the project's own settings. The rules of other plugins that need types are listed in `typed.go`.

A run of a config that names `import-x/no-extraneous-dependencies` places a `package.json` that declares no dependency,
where neither the config set nor the files of the run hold one.

`@eslint-react` also reads `settings["react-x"]` from the project's config (`version`, `importSource`,
`compilationMode` and others). Those change what its rules find, so where the printed config holds any, the read of
the config puts them in the options of each `@eslint-react` rule that is on, under `settings.react-x`: the rule then
differs from the preset's. They are reported, not refused.

A `version` written as x.y.z is no difference from the preset. Below 19.0.0 it stays one on `no-context-provider`,
`no-forward-ref`, `no-unstable-context-value` and `no-use-context`, which look at nothing or at less there. Any other
value of `version` is a difference on each `@eslint-react` rule that is on. With no `version`, or `detect`, the
plugin of ESLint takes the React it finds installed.

## Newer releases of four plugins

The read knows the rules of four plugins as one release of each has them: `typescript-eslint` 8.74.0,
`@vitest/eslint-plugin` 1.6.28, `@tanstack/eslint-plugin-query` 5.108.6 and `@eslint-react` 5.28.8. Another release of
the same major, or an older one, is read with these lists, so which of its listed rules need types is taken from the
release named here. For a listed rule that needs types the TypeScript print decides, at these releases and at any other of
the same major. So at another release, a listed rule that needs no types there and is off for JavaScript files is not
seen.

A rule that is on and that the list does not hold is never equal to the preset's: its options carry `release.table`,
and `release.installed` where the printed config states the plugin's release. So do the options of an `@eslint-react`
rule that is on, at another release with a `settings["react-x"].version` below 19.0.0, other than the four rules named
above. Such a rule of `typescript-eslint` is read from both printed configs and the weaker shown, though the preset
writes it as one that needs types. A newer major of `typescript-eslint` does not run, where the printed config states
its release.

The printed config states no release of `@tanstack/eslint-plugin-query`, so a newer major of it is not seen; a rule of
it that the list does not hold is still marked.

## What did not run

A config file of more than 1 MiB is sent without its bytes, and the run is refused, naming the file. An ESLint that exits
other than 0 with no finding read from any file did not run.

## Plugins the preset can register

Only a package with a row in `plugins/installs.yaml` that the manifest's install line names. Today (4.0.0) that is
`typescript-eslint` (the `@typescript-eslint` prefix) and the plugins of the prefixes `@eslint-community/eslint-comments`,
`@eslint-react`, `@tanstack/query`, `better-tailwindcss`, `check-file`, `i18next`, `import-x`, `jsx-a11y-x`, `react`, `react-hooks`, `react-refresh`,
`react-you-might-not-need-an-effect`, `storybook`, `vitest` and `zod`. `@vitest/eslint-plugin` needs Node 22 or later. A rule
of another plugin is refused, naming the rule, rather than written without its registration.

The install is one `npm install` with `--legacy-peer-deps`: `eslint-plugin-react` 7.37.5 declares no eslint 10 (its peer
range stops at `^9.7`), and npm takes the flag for the whole install. The waiver comes out when the react rules move to a
plugin that declares eslint 10.

## A rulebook's own rules

A rule of a prefix that is not in the table above is registered from the code the rulebook ships, where its entry
names it (`checker`: a package of the project and a folder of that package). The built config imports `plugin` from
`<package>/<folder>/dist/plugin/index.js` and registers it under the rule's prefix, so a run fails where the package is
not installed. An entry of such a rule with no `checker` is refused, and so are two checkers for one prefix, and a
checker on a core rule or on a prefix in the table. The build asks for no install of the package.

## The test that runs ESLint

`TestPresetRunsUnderPnpmIsolated` (in `_pnpm/`, a member of the Taskfile of its own, `plugins-pnpm`, that `go-tests` does
not run: a folder with a leading underscore is left out of `./...`) copies `_pnpm/fixture/` (isolated linker, no
hoisting, `packageManager` pinned, lockfile frozen), takes the built file that case `19-preset` holds (`gragas plugin test`
holds that file to the plugin's own answer), and runs ESLint with `--max-warnings 0`: the good JavaScript and TypeScript
files pass, the bad ones fail with the plugin's rule, and the same project without the preset's registration fails
because the plugin is not found. It needs `corepack` and `node` on the PATH and the npm registry.

`TestTheLineBuildGivesBringsTheBuiltRules`, beside it, places that built file under `.gragas/presets/eslint/` and takes
it in by the line `build` gives: a file that breaks a built rule has the finding, and none without the line.

The ESLint plugin wraps the SDK's plan: the config round runs `--print-config` on the plugin's own `probe.js` and
`probe.ts` at the sandboxed level, since an ESLint config is code. A rule that needs types is read from the `probe.ts`
print; of any other rule that both prints hold, the weaker is read, and at one
severity the JavaScript print's options are given: the TypeScript file's are not seen. A rule that one print alone holds
is read from that print and not counted as off in the other, so a plain rule set for `**/*.ts` only reads as on although
`.js` files are not held to it. What a config holds for `.tsx` files alone is not seen, and of a
folder named plainly the read tells only where a rule is not on or is weaker.
