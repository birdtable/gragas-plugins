# golangci-lint

The golangci-lint plugin. It does not extend: it places `golangci.yml`, and the setting is
`golangci-lint run --config <the placed file>`. Its standard rule set is `standard.yaml`, folded into the project's
entries by `fold.go`. The manifest's answer is held by `answers_test.go` and its cases by `cases_test.go`.
