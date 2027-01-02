# prettier

The Prettier plugin checks that TypeScript, JavaScript and JSON files are written as Prettier writes them, for the
`source` target. It takes Prettier 3.9.10 and later 3.9 versions, and only checks (`--check`): it never writes a file. Its one entry is `format`.

## The config

One config, at the project's root: `.prettierrc` or `.prettierrc.{json,yaml,yml,toml}`. A config that is code, a shared config (a
string), a `package.yaml`, a second config and a config in a folder below are refused. A `package.json` or
`package.yaml` with no `prettier` key is no config. The plugin reads the config and hands Prettier what it read, so Prettier runs no file of the
project.

Served, at the top and in `overrides`: `arrowParens`, `bracketSameLine`, `bracketSpacing`,
`embeddedLanguageFormatting`, `endOfLine`, `experimentalOperatorPosition`, `experimentalTernaries`,
`htmlWhitespaceSensitivity`, `jsxSingleQuote`, `objectWrap`, `printWidth`, `proseWrap`, `quoteProps`, `semi`,
`singleAttributePerLine`, `singleQuote`, `tabWidth`, `trailingComma`, `useTabs` and `vueIndentScriptAndStyle`. Every
other key is refused by name, `plugins`, `parser`, `rangeStart`, `rangeEnd`, `requirePragma` and `checkIgnorePragma`
among them. Without a config, Prettier's defaults hold.
A config is tried over a `.js` file: a wrong value in an override for other files shows only in the run, which then
did not happen.

No config that passes writes a file or names code to run. The served options say how code is written, and a project's
choice of them is no finding. Two of them leave something unlooked at, with no finding: `endOfLine: "auto"` the line
ends, and `embeddedLanguageFormatting: "off"` the embedded code. The plugin's own run reads no `.editorconfig`.
The run in CI does, under the built file, so the two can differ where a project's `.editorconfig` sets what the
built file does not.

## What `build` places

`build` writes two files into `.gragas/presets/prettier`, and the run in CI takes both:

```sh
node .gragas/presets/prettier/run.mjs --config .gragas/presets/prettier/prettier.json
```

`run.mjs` starts the project's installed Prettier with `--check`, the built `prettier.json`, the project folder's
`.gitignore` as the ignore list and `!.gragas`, so the files gragas writes are not held to the project's options. It
takes no other word, and drops `PRETTIER_PERF_REPEAT` and `PRETTIER_EXPERIMENTAL_CLI`, which change what the run is.
The plugin refuses a `run.mjs` that is not the text `build` writes.
Node also looks for Prettier in the folders above the project and in `NODE_PATH`, as a monorepo that installs at its
top needs; a Prettier found there is not held to the plugin's versions.

`prettier.json` holds the project's own options and nothing else: Prettier's one entry says that files are formatted,
not how. They stand in `project.json`, beside the built file, as a Prettier config in JSON with the served keys above.

Prettier reads a pattern with a slash from the config's own folder, which here is not the project's, so `build`
refuses every `files` or `excludeFiles` pattern of `overrides` that holds one. A pattern without a slash matches by
file name in any folder: write `*.json` where a config had `**/*.json`.

The check is one run with one config and no severity. What a rulebook or a decision asks of one folder alone, or
asks to be off, lower or a warning, is listed as not done.

Anything else that formats the project has to name the same config:

- A `format` script takes `--config .gragas/presets/prettier/prettier.json "!.gragas"` too. Without the first,
  `prettier --write .` reads the config at the root, or Prettier's defaults where there is none, and may write what the check refuses.
  Without the second, `--write` rewrites gragas's own files.
- An editor that formats on save reads the project's `.prettierrc`, not the file `build` places. Point it at
  `.gragas/presets/prettier/prettier.json`, or it may format otherwise than the check reads.

`compare` names `endOfLine: "auto"` and `embeddedLanguageFormatting: "off"`, in `project.json` and in the built
file.

## What the run in CI leaves out

- Every file under the root's `.gragas` folder, a file of the project's own there too.
- A file that git tracks and the project folder's `.gitignore` names. No other `.gitignore` is read.
- What a `prettier-ignore` comment keeps back, with no finding: the plugin's own run finds the comment.
- The `prettier` key of a `package.json` or `package.yaml`: the run takes the config it is given.
- Markdown, YAML, CSS, SCSS, Less, HTML, Vue, GraphQL, Handlebars, JSON5 and JSONC files are checked by the run in CI
  as far as Prettier reads them, and not by the plugin's own run.

## What is checked

This is the plugin's own run, with `gragas check`.

The ignore files, `.gitignore` and `.prettierignore`, are set aside, so a file they name is checked. A file in
`node_modules` or a version control folder, one with another extension, and one whose name holds `*?[]{}()` or starts
with `!` or `-` are refused.

A `package.json` other than the config, with a `prettier` key, is not checked, and the run says why.

A `prettier-ignore` comment keeps code from Prettier's check, so a file that holds that word anywhere in its text, in a
string too, is a finding at that line.

Prettier names a file that differs and counts them. It names no clean file: a clean answer rests on the list above,
which closes each way a file could be passed over. An error, a count that does not fit or a missing file means the
check did not run.

## Setting Prettier up for gragas

gragas starts no program below the project, so a program in the project's own `node_modules` is refused, also when a
`tool-paths` line names it. Install Prettier in a folder of its own outside every project, at a version in the plugin's
range (`>=3.9.10 <3.10.0`):

```sh
npm install --prefix /home/me/tools/prettier prettier@3.9.10
```

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.json`). Both paths are absolute:

```json
{
  "version": 1,
  "tool-paths": {
    "/home/me/src/shop": {
      "prettier@3.9.10": "/home/me/tools/prettier/node_modules/.bin/prettier"
    }
  }
}
```

To name it for every project, write the `prettier@3.9.10` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
