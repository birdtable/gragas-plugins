# tsc

The TypeScript compiler plugin. It extends: the config holds `"extends": "<package>/presets/tsc/tsconfig.json"`, and
the installed build is read from the package's `package.json` through the manifest's `locate`. The manifest's answer is
held by `answers_test.go`.

## What the preset refuses

An entry's key is a compiler option of TypeScript 6.0.3 that a tsconfig can set; `options.txt` lists them, from the
compiler's `optionDeclarations`, and moves with the pin. Any other key is refused by name, whether it is misspelled,
limited to the command line, or added by a newer TypeScript. An entry with options of its own is refused too: a
compiler option is its value alone.

The preset is one file, `tsconfig.json`.
