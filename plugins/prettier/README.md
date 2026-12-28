# prettier

The Prettier plugin checks that TypeScript, JavaScript and JSON files are written as Prettier writes them, for the
`source` target. It takes Prettier 3.9.10 and later 3.9 versions, and only checks (`--check`): it never writes a file. Its one entry is `format`.

## The config

One config, at the project's root: `.prettierrc`, `.prettierrc.{json,yaml,yml,toml}` or the `prettier` object of
`package.json`. A config that is code, a shared config (a string), a `package.yaml`, a second config and a config in a
folder below are refused. A `package.json` or `package.yaml` with no
`prettier` key is no config. The plugin reads the config and hands Prettier what it read, so Prettier runs no file of the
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
ends, and `embeddedLanguageFormatting: "off"` the embedded code. `.editorconfig` is not read.

The plugin has no `build` and no `compare`: its one entry says that files are formatted, and the options that say how
are the project's own.

## What is checked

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

Then name it under `tool-paths` in gragas's settings file (`~/.config/gragas/settings.yaml`). Both paths are absolute:

```yaml
version: 1
tool-paths:
  "/home/me/src/shop":
    "prettier@3.9.10": "/home/me/tools/prettier/node_modules/.bin/prettier"
```

To name it for every project, write the `prettier@3.9.10` line in the tools file instead.
Set `sandbox: netblock` in the same file: gragas reads this plugin's config only behind that block.
gragas's `docs/settings.md`, "A node tool", says more.
