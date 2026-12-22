# golangci-lint

The golangci-lint plugin. It does not extend: it places `golangci.json` (under `.gragas/presets/golangci-lint/`), and the setting is
`golangci-lint run --config <the placed file>`. The tool reads a JSON config (see
https://golangci-lint.run/docs/configuration/file/, which lists a JSON file, `.golangci.json` by default, beside the YAML, TOML and HCL forms).

The preset is strict JSON with no mark comment and no settings input: gragas merges the project's own
`project.json` into it with the SDK's `Merge` (objects key by key, the project winning, a list the project writes
its own whole), and the merge reads JSON only. The engine sends `project.json` to the merge at the path of the
manifest's `merge.file`, `golangci.json`; the merge refuses a project file at any other path (`merge.go`). Its standard rule set is `standard.yaml`, folded into the project's
entries by `fold.go`. The manifest's answer is held by `answers_test.go`, its cases by `cases_test.go`, and the merge
by `merge_test.go` and the goldens of `3.0.0/testdata/golden`.
