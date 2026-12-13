# tsc

The TypeScript compiler plugin. It extends: the config holds `"extends": "<package>/presets/tsc/tsconfig.json"`, and
the installed build is read from the package's `package.json` through the manifest's `locate`. The manifest's answer is
held by `answers_test.go`.
