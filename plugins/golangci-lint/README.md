# golangci-lint

The golangci-lint plugin. It does not extend: it places `golangci.json` (under `.gragas/presets/golangci-lint/`), and the setting is
`golangci-lint run --config <the placed file>`. The tool reads a JSON config (see
https://golangci-lint.run/docs/configuration/file/, which lists a JSON file, `.golangci.json` by default, beside the YAML, TOML and HCL forms).

**gragas does not read `project.json` yet.** A linter or an exclusion written there does not run: gragas reports the file as
not used. The merge below is what the plugin answers when gragas asks for it.

The placed file sets `run.relative-path-mode` to `gomod`, so a path in it is read from the module's root and not from the
file's own folder below `.gragas/`. A `project.json` that sets another mode is refused.

The preset is strict JSON with no mark comment and no settings input: gragas merges the project's own
`project.json` into it with the SDK's `Merge` (objects key by key, the project winning, a list the project writes
its own whole), and the merge reads JSON only. The engine sends `project.json` to the merge at the path of the
manifest's `merge.file`, `golangci.json`; the merge refuses a project file at any other path (`merge.go`). Its standard rule set is `standard.yaml`, folded into the project's
entries by `fold.go`. The manifest's answer is held by `answers_test.go`, its cases by `cases_test.go`, and the merge
by `merge_test.go` and the goldens of `3.0.0/testdata/golden`.

## A run over named files

golangci-lint takes named files of one folder only, and only `.go` files, so the plan runs it once a folder
(`run.go`): sixteen steps a round, three rounds, at most 48 folders, and more are refused. The findings answer holds one
`ran` for all the runs. It is false where a named file is not `.go`, where a run failed (the answer then says the tool's
own error text), and where a folder has `typecheck` findings alone, since the tool runs no other linter over code it
cannot type-check. A run over the whole project names no file and is one run.

## Not yet tested at the pinned gragas

`gragas plugin test` has not been run on the 3.0.0 bundle at the gragas commit that `gate/pins.conf` names. The first run is
CI's plugins job; take this section out once it has passed.
