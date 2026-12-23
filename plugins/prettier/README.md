# prettier

The Prettier plugin checks that TypeScript, JavaScript and JSON files are written as Prettier writes them, for the
`source` target. It takes Prettier 3.9 and only checks (`--check`): it never writes a file. Its one entry is `format`.

## The config

One config, at the project's root: `.prettierrc`, `.prettierrc.{json,yaml,yml,toml}` or the `prettier` object of
`package.json`. A config that is code, a shared config (a string), a `package.yaml`, a second config and a config in a
folder below are refused. The plugin reads the config and hands Prettier what it read, so Prettier runs no file of the
project.

Served, at the top and in `overrides`: `arrowParens`, `bracketSameLine`, `bracketSpacing`,
`embeddedLanguageFormatting`, `endOfLine`, `experimentalOperatorPosition`, `experimentalTernaries`,
`htmlWhitespaceSensitivity`, `jsxSingleQuote`, `objectWrap`, `printWidth`, `proseWrap`, `quoteProps`, `semi`,
`singleAttributePerLine`, `singleQuote`, `tabWidth`, `trailingComma`, `useTabs` and `vueIndentScriptAndStyle`. Every
other key is refused by name, `plugins`, `parser`, `rangeStart`, `rangeEnd`, `requirePragma` and `checkIgnorePragma`
among them. Without a config, Prettier's defaults hold.
A config is tried over a `.js` file: a wrong value in an override for other files shows only in the run, which then
did not happen.

A project's options are its own and are no finding. `endOfLine: "auto"` and `embeddedLanguageFormatting: "off"` are
such choices, and leave line ends and embedded code unlooked at. `.editorconfig` is not read.

## What is checked

`.gitignore` and `.prettierignore` are set aside, so a file they name is checked. A file in `node_modules` or a version
control folder, one with another extension, and one whose name holds `*?[]{}()` or starts with `!` or `-` are refused.

A `package.json` other than the config, with a `prettier` key, is not checked, and the run says why.

A file that holds `prettier-ignore` anywhere in its text, in a string too, is a finding at that line.

Prettier names a file that differs and counts them. It names no clean file: a clean answer rests on the list above,
which closes each way a file could be passed over. An error, a count that does not fit or a missing file means the
check did not run.
