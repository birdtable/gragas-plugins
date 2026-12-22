# eslint

The ESLint plugin. From 1.1.0 its preset is a flat config array, and the bare `{ rules }` object of earlier bundles is
not written any more.

## Setting ESLint up for gragas

gragas does not start a program inside the project, since any commit could change it. So it needs an ESLint of its own:

1. Install ESLint in a folder of your own outside the project, at a version in the plugin's range (3.1.0:
   `>=10.13.0 <11.0.0`):

   ```sh
   mkdir ~/gragas-eslint
   cd ~/gragas-eslint
   npm install --save-exact eslint@10.16.0
   ```

2. Name its `node_modules/.bin/eslint` under `tool-paths` in gragas's settings file
   (`~/.config/gragas/settings.yaml`). Both paths are absolute, and the project's is written with no link in it, as
   `pwd -P` prints it.
3. Set `sandbox: netblock` in the same file: an ESLint config is code, and gragas reads it only behind that block.

```yaml
version: 1
sandbox: netblock
tool-paths:
  "/path/to/your-project":
    "eslint@10.16.0": "/path/to/gragas-eslint/node_modules/.bin/eslint"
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

## The preset

`eslint.config.js` (the path the manifest names) is a JS module whose default export is an array of config objects:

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

One key is a setting and not a rule: `linterOptions.reportUnusedDisableDirectives`. The preset writes it under
`linterOptions`, in an object of its own, with the entry's severity, and a read of the printed config reports it. It
takes no options. ESLint prints it in every config (`warn` unless the project says otherwise), so every read holds it.

Any other key with a dot, and the name of a config object's member (`ignores`, `languageOptions`, `globals`,
`allowDefaultProject` and the like), is refused by name. These name the project's own folders, so they stay in the
project's `eslint.config.js`.

A rule's options are written as they are, nested objects included. A binding's `value` that is a string or a number is
written as the rule's one option: `["error", "error-handling-correctness-only"]`. A read of a config gives the option
back as the entry's `value` for `@typescript-eslint/return-await`, the one rule the rulebook binds with a value. For
every other rule it stays the entry's `options`. For `return-await`, `in-try-catch` is tighter than
`error-handling-correctness-only`. There is no order for any other value or rule, so another changed value is neither
tighter nor looser.

A value that is a list, an object or a boolean, and a value beside options, are refused by name. Options that are a
list or a plain string are refused too: a plain string is a binding's `value`.

## What a project writes

The project's own `eslint.config.js` spreads the preset and adds its own objects after it:

```js
import preset from "./gragas.eslint.config.js";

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
than under the project's own settings.

## Plugins the preset can register

Only a package with a row in `plugins/installs.yaml` that the manifest's install line names. Today (3.1.0) that is
`typescript-eslint` (the `@typescript-eslint` prefix) and the plugins of the prefixes `@eslint-community/eslint-comments`,
`@tanstack/query`, `check-file`, `i18next`, `import-x`, `jsx-a11y-x`, `react`, `react-hooks`,
`react-you-might-not-need-an-effect`, `vitest` and `zod`. `@vitest/eslint-plugin` needs Node 22 or later. A rule
of another plugin is refused, naming the rule, rather than written without its registration.

The install is one `npm install` with `--legacy-peer-deps`: `eslint-plugin-react` 7.37.5 declares no eslint 10 (its peer
range stops at `^9.7`), and npm takes the flag for the whole install. The waiver comes out when the react rules move to a
plugin that declares eslint 10.

## The test that runs ESLint

`TestPresetRunsUnderPnpmIsolated` (in `_pnpm/`, a member of the Taskfile of its own, `plugins-pnpm`, that `go-tests` does
not run: a folder with a leading underscore is left out of `./...`) copies `_pnpm/fixture/` (isolated linker, no
hoisting, `packageManager` pinned, lockfile frozen), takes the preset that case `19-preset` holds (`gragas plugin test`
holds that file to the plugin's own answer), and runs ESLint with `--max-warnings 0`: the good JavaScript and TypeScript
files pass, the bad ones fail with the plugin's rule, and the same project without the preset's registration fails
because the plugin is not found. It needs `corepack` and `node` on the PATH and the npm registry.

The ESLint plugin wraps the SDK's plan: the config round runs `--print-config` on the plugin's own `probe.js` and
`probe.ts` at the sandboxed level, since an ESLint config is code. A rule that needs types is read from the `probe.ts`
print; of any other rule that both prints hold, the weaker is read, and at one
severity the JavaScript print's options are given: the TypeScript file's are not seen. A rule that one print alone holds
is read from that print and not counted as off in the other, so a plain rule set for `**/*.ts` only reads as on although
`.js` files are not held to it. What a config holds for other paths (`.tsx` or `test/` alone) is not seen.
