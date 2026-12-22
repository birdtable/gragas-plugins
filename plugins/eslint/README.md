# eslint

The ESLint plugin. From 1.1.0 its preset is a flat config array, and the bare `{ rules }` object of earlier bundles is
not written any more.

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
takes no options. ESLint prints it in every config (`warn` unless the project says otherwise), so every read holds it,
and the manifest names it under `preset.readback.defaults`: a preset that does not set it is still read back as itself.

Any other key with a dot, and the name of a config object's member (`ignores`, `languageOptions`, `globals`,
`allowDefaultProject` and the like), is refused by name. These name the project's own folders, so they stay in the
project's `eslint.config.js`.

A rule's options are written as they are, nested objects included. Options that are a list or a plain string (the
`"always"` of `eqeqeq`, the lists of `naming-convention`) are not written yet: the plugin refuses them by name,
in `options`.
A binding's `value` is refused too, for every rule and by name: the adapter places none, and a read of a config gives
none. The severity says how loud a rule is, and `options` what it is set to.

## What a project writes

The project's own `eslint.config.js` spreads the preset and adds its own objects after it:

```js
import preset from "./gragas.eslint.config.js";

export default [...preset /* , the project's own objects */];
```

The preset sets typescript-eslint's parser on `ts`, `mts`, `cts` and `tsx` files and `ecmaFeatures.jsx` on `jsx` and
`tsx`, so a project adds no parser of its own.

A rule that needs type information (`no-floating-promises` is one) is written for TypeScript files only, with
`projectService: true`. A project needs a `tsconfig.json` that holds the linted files. `typed_rules.json` says which
rules need types (made by `_pnpm/typed_rules.mjs`); a typescript-eslint rule it does not know counts as one. A run
whose config set holds no `tsconfig.json` places one with `strict: true`, so a typed rule may answer otherwise there
than under the project's own settings.

## Plugins the preset can register

Only a package with a row in `plugins/installs.yaml` that the manifest's install line names. Today (3.0.0) that is
`typescript-eslint` (the `@typescript-eslint` prefix) and the plugins of the prefixes `@eslint-community/eslint-comments`,
`@tanstack/query`, `import-x`, `jsx-a11y-x`, `react`, `react-hooks`, `react-you-might-not-need-an-effect` and `zod`. A rule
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
